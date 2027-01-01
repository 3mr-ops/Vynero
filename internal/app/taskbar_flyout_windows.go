//go:build windows

package app

import (
	"context"
	"golang.org/x/sys/windows"
	"slices"
	"sort"
	"strings"
	"time"
	"unsafe"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"vinyl/internal/l10n"
	"vinyl/internal/spotify"
)

type taskbarPlaylistEntry struct {
	id, name, art string
	count         int
	countKnown    bool
	local, owned  bool
}

func taskbarFlyoutPosition(d mygo.Display, anchor mygo.Rectangle, width, height int) mygo.Point {
	work := d.WorkArea
	x := anchor.X + (anchor.Width-width)/2
	y := anchor.Y - height - 8
	if anchor.Y+anchor.Height/2 < work.Y+work.Height/2 {
		y = anchor.Y + anchor.Height + 8
	}
	if anchor.Height > anchor.Width {
		y = anchor.Y + (anchor.Height-height)/2
		if anchor.X+anchor.Width/2 < work.X+work.Width/2 {
			x = anchor.X + anchor.Width + 8
		} else {
			x = anchor.X - width - 8
		}
	}
	return mygo.Point{X: max(work.X, min(x, work.X+work.Width-width)), Y: max(work.Y, min(y, work.Y+work.Height-height))}
}

func (a *app) closeTaskbarFlyout() {
	if w := a.taskbarFlyout.win; w != nil {
		a.taskbarFlyout.progress.cancel()
		a.taskbarFlyout = taskbarFlyoutState{}
		w.Close()
	}
}

func (a *app) toggleTaskbarFlyout() {
	if a.taskbarFlyout.win != nil {
		a.closeTaskbarFlyout()
		return
	}
	if a.taskbarWidget == nil || a.quitting {
		return
	}
	anchor := a.taskbarWidget.Bounds()
	d := mygo.Screen.DisplayMatching(anchor)
	width := min(348, max(200, d.WorkArea.Width-16))
	height := min(470, max(250, d.WorkArea.Height-16))
	pos := taskbarFlyoutPosition(d, anchor, width, height)
	a.restoreLocalCatalog()
	a.taskbarFlyout = taskbarFlyoutState{account: a.playlistFolderAccount()}
	w := mygo.NewWindow(mygo.WindowOptions{Title: appName + " · " + l10n.T("Playlist player"), Position: &pos, Width: width, Height: height, Frameless: true, Transparent: true, UseContentSize: true, AlwaysOnTop: true, SkipTaskbar: true, Content: ui.View(a.taskbarFlyoutView)})
	a.taskbarFlyout.win = w
	w.OnClosed(func() {
		if a.taskbarFlyout.win == w {
			a.taskbarFlyout.progress.cancel()
			a.taskbarFlyout = taskbarFlyoutState{}
		}
	})
	w.ShowInactive()
	a.watchTaskbarFlyout(w)
}

func (a *app) taskbarPlaylistEntries() []taskbarPlaylistEntry {
	entries := make([]taskbarPlaylistEntry, 0, len(a.mine)+len(a.saved)+len(a.localFiles.catalog.lists))
	seen := make(map[string]bool)
	add := func(pl spotify.Playlist, owned bool) {
		if seen[pl.ID] || (!pl.Liked() && !strings.HasPrefix(pl.ID, "spotify:playlist:")) {
			return
		}
		seen[pl.ID] = true
		// Library cards may omit the provider track total. Zero in an unloaded
		// summary does not establish that the playlist is empty. Prefer the
		// existing detail cache and never fetch every playlist just to count it.
		count := max(pl.TrackCount, len(pl.Tracks))
		known := count > 0
		if detail := a.playlists[pl.ID]; detail != nil {
			count = max(detail.TrackCount, len(detail.Tracks))
			known = true
		}
		entries = append(entries, taskbarPlaylistEntry{id: pl.ID, name: pl.DisplayName(), art: a.appearanceArt(pl.ID, pl.CoverURL), count: count, countKnown: known, owned: owned && !pl.Liked()})
	}
	for _, p := range a.mine {
		add(p, a.ownedSpotifyPlaylistURL(&p) != "")
	}
	for _, p := range a.saved {
		add(p, false)
	}
	for i := range a.localFiles.catalog.lists {
		p := &a.localFiles.catalog.lists[i]
		entries = append(entries, taskbarPlaylistEntry{id: devicePlaylistPrefix + p.ID, name: p.Name, art: a.localCollectionArt(p), count: len(p.Paths), countKnown: true, owned: true, local: true})
	}
	return entries
}

// A dedicated request never changes the main page or its pending navigation.
// A late response cannot act on a different playlist or signed-in account.
var taskbarRequestPlaylist func(*app, string, func(*spotify.Playlist, error))

// Synthetic tests replace the progressive boundary, never the active account.
var taskbarRequestPlaylistProgress func(*app, string, func(*spotify.Playlist), func(*spotify.Playlist, error))

func (a *app) taskbarOpenPlaylist(id string) {
	s := &a.taskbarFlyout
	if s.selection == id && s.loading == id {
		return
	}
	s.progress.cancel()
	s.progress = taskbarPlaylistProgress{}
	s.selection = id
	s.trackRows = ui.ListState{}
	s.generation++
	s.loading, s.failed = "", ""
	if deviceFolderID(id) != "" || a.playlists[id] != nil {
		return
	}
	s.loading = id
	gen, account, win := s.generation, s.account, s.win
	ctx, cancel := context.WithCancel(context.Background())
	s.progress.stop = cancel
	current := func() bool {
		f := &a.taskbarFlyout
		return ctx.Err() == nil && f.win == win && f.generation == gen && f.account == account && f.selection == id && a.playlistFolderAccount() == account
	}
	partial := func(p *spotify.Playlist) {
		if !current() || p == nil || p.ID != id {
			return
		}
		f := &a.taskbarFlyout
		f.progress.partial = p
		if f.win != nil {
			f.win.Invalidate()
		}
	}
	got := func(p *spotify.Playlist, err error) {
		if !current() {
			return
		}
		f := &a.taskbarFlyout
		pending := f.progress.pending
		f.progress.cancel()
		f.loading = ""
		if err != nil || p == nil || p.ID != id {
			f.failed = id
		} else {
			f.progress.partial = nil
			a.setCachedPlaylist(id, p)
			if pending != nil {
				if at, ok := pending.resolve(p); ok {
					a.taskbarPlaySelected(id, at, pending.shuffle)
				}
			}
		}
		if f.win != nil {
			f.win.Invalidate()
		}
	}
	if taskbarRequestPlaylistProgress != nil {
		taskbarRequestPlaylistProgress(a, id, partial, got)
		return
	}
	if taskbarRequestPlaylist != nil {
		taskbarRequestPlaylist(a, id, got)
		return
	}
	go func() {
		p, err := spotify.PlaylistDetailProgress(ctx, id, func(p *spotify.Playlist) {
			// Publish to the popup independently of the main window (which
			// may be minimized). Do not queue a backlog of page callbacks.
			mygo.RunOnMain(func() { partial(p) })
		})
		mygo.RunOnMain(func() { got(p, err) })
	}()
}

// All playback operations use the existing collection entry points. Tests
// replace these boundaries, never hit the account or play a real file.
var taskbarPlayProviderCollection func(*app, *spotify.Playlist, int)
var taskbarPlayDeviceCollection func(*app, *localPlaylist, int, bool)
var taskbarAddProviderSong func(*app, string, spotify.Track)

func (a *app) taskbarPlaySelected(id string, at int, shuffle bool) {
	if list := a.deviceFolderList(id); list != nil {
		if taskbarPlayDeviceCollection != nil {
			taskbarPlayDeviceCollection(a, list, at, shuffle)
		} else {
			a.playLocalView(list, at, shuffle)
		}
		return
	}
	p := a.playlists[id]
	if p == nil {
		s := &a.taskbarFlyout
		if s.selection == id && s.loading == id {
			s.progress.queue(at, shuffle)
		}
		return
	}
	if len(p.Tracks) == 0 {
		return
	}
	if at < 0 {
		if shuffle {
			at = randomPlayable(p.Tracks)
		} else {
			at = firstPlayable(p.Tracks)
		}
	}
	if at < 0 || at >= len(p.Tracks) || !p.Tracks[at].Playable() {
		return
	}
	pl := a.playbackPlayer()
	if pl.Shuffle() != shuffle {
		pl.ToggleShuffle()
	}
	if taskbarPlayProviderCollection != nil {
		taskbarPlayProviderCollection(a, p, at)
	} else {
		a.playCollection(spotify.HomeItem{List: p}, p.Tracks, at)
	}
}
func (a *app) taskbarAddCurrent(id string) {
	tr := a.playbackPlayer().Current()
	if tr == nil || tr.Episode {
		return
	}
	if tr.Local {
		list := a.deviceFolderList(id)
		if list == nil {
			return
		}
		for _, song := range a.localFiles.songs {
			if a.localTrack(song).ID == tr.ID {
				a.setLocalMembership(list, song.path, true)
				a.taskbarFlyout.adding = false
				return
			}
		}
		return
	}
	p := a.editable(id)
	if a.ownedSpotifyPlaylistURL(p) == "" {
		return
	}
	if taskbarAddProviderSong != nil {
		taskbarAddProviderSong(a, id, *tr)
	} else {
		a.addTo(id, []spotify.Track{*tr})
	}
	a.taskbarFlyout.adding = false
}

// Both the header and the popup's own browser-back input share this path.
// A root-level Back is a no-op (Escape or the explicit X dismisses it).
func (a *app) taskbarFlyoutBack() {
	s := &a.taskbarFlyout
	switch {
	case s.options:
		s.options = false
	case s.adding:
		s.adding = false
	case s.selection != "":
		s.progress.cancel()
		s.progress = taskbarPlaylistProgress{}
		s.selection = ""
		s.generation++
		s.loading, s.failed = "", ""
	}
}

func (a *app) taskbarFlyoutView(c *ui.Context) {
	s := &a.taskbarFlyout
	if account := a.playlistFolderAccount(); s.account != account {
		s.progress.cancel()
		s.progress = taskbarPlaylistProgress{}
		s.account = account
		s.selection = ""
		s.adding = false
		s.options = false
		s.playlistRows, s.trackRows, s.addRows = ui.ListState{}, ui.ListState{}, ui.ListState{}
		s.generation++
		s.loading, s.failed = "", ""
	}
	pl := a.playbackPlayer()
	tr := pl.Current()
	// Resolve from the same inherited context and exact surface palette as
	// the strip, before applying the popup's own UI theme.
	appearance := a.settings.TaskbarTheme
	accent := a.trackAccent(tr, paletteFor(c.Theme()).accent)
	style := taskbarWidgetColors(appearance, a.settings.TaskbarPalette, a.settings.TaskbarColor, accent)
	theme := *ui.DarkTheme()
	if taskbarLuma(style.ink) < 128 {
		theme = *ui.LightTheme()
	}
	theme.Font = appFont()
	theme.IconPack = effectiveIconPack(&a.settings)
	theme.Background = style.body
	theme.Surface = style.surface
	theme.Accent = style.accent
	theme.AccentText = style.buttonInk
	c.SetTheme(&theme)
	c.OnShortcut(0, ui.KeyEscape, a.closeTaskbarFlyout)
	c.OnShortcut(0, ui.KeySpace, pl.TogglePlay)
	// MyGo converts WM_XBUTTONUP (XBUTTON1) and browser-back app commands
	// to KeyBack for this HWND's native surface. No global input hook.
	c.OnShortcut(0, ui.KeyBack, a.taskbarFlyoutBack)
	backKey := ui.KeyLeft
	if c.Direction() == ui.RightToLeft {
		backKey = ui.KeyRight
	}
	c.OnShortcut(ui.Alt, backKey, a.taskbarFlyoutBack)
	ink, muted := style.ink, style.ink.Alpha(.64)
	entries := a.taskbarPlaylistEntries()
	title := l10n.T("Playlists")
	if s.options {
		title = l10n.T("Settings")
	} else if s.adding {
		title = l10n.T("Add to playlist")
	} else if s.selection != "" {
		for _, p := range entries {
			if p.id == s.selection {
				title = p.name
				break
			}
		}
	}
	// One continuous surface, rather than a whole strip renderer squeezed
	// into every section. Retain the chosen skin's tones, trim and material.
	c.Root().Background(ui.Transparent)
	radius := min(float32(14), taskbarAppearanceRadius(appearance, a.settings.TaskbarRadius))
	frame := ui.Column(c.Key("flyout-frame")).Fill().Gap(0).Background(style.body).TextColor(ink).Radius(radius).Clip().Draw(func(p *ui.Painter, r ui.Rect) {
		drawTaskbarFlyoutSurface(p, r, appearance, style, radius)
	})
	if !c.Preferences().ReduceMotion {
		// An ElementTransition cannot enter on the first frame of a brand
		// new window. Seed a pose and animate it on the next scheduled frame.
		pose := ui.Pose{}
		if s.hiding {
			pose = ui.Pose{Y: 10, Fade: .96}
		} else if !s.opened {
			pose = ui.Pose{Y: 10, Fade: .78}
			s.opened = true
			c.After(16 * time.Millisecond)
		}
		frame.AnimatePose(pose, ui.Animation{Duration: 220 * time.Millisecond, PacedFPS: 60})
	} else {
		s.opened = true
	}
	frame.Children(func() {
		ui.Row(c.Key("flyout-header")).Height(42).Shrink(0).PaddingX(9).Gap(5).AlignItems(ui.Center).Children(func() {
			if s.options || s.adding || s.selection != "" {
				back, _ := navChevrons(c)
				if iconButton(c.Key("back"), back, 15, ink, l10n.T("Back")).Clicked() {
					a.taskbarFlyoutBack()
				}
			}
			metadataText(c, title).FontSize(15).FontWeight(700).SingleLine().Grow(1).MinWidth(0)
			if s.selection != "" && !s.adding && !s.options {
				if iconButton(c.Key("play-list"), iconPlay, 15, ink, l10n.T("Play playlist")).Clicked() {
					a.taskbarPlaySelected(s.selection, -1, false)
				}
				if iconButton(c.Key("shuffle-list"), iconShuffle, 15, ink, l10n.T("Shuffle playlist")).Clicked() {
					a.taskbarPlaySelected(s.selection, -1, true)
				}
			} else if !s.options && !s.adding {
				if iconButton(c.Key("options"), iconSettings, 15, ink, l10n.T("Settings")).Clicked() {
					s.options = true
				}
			}
			if iconButton(c.Key("close"), iconX, 14, muted, l10n.T("Close")).Clicked() {
				a.closeTaskbarFlyout()
			}
		})
		ui.Box(c).Height(1).FillWidth().Background(ink.Alpha(.075))
		pageKey := "playlists"
		if s.options {
			pageKey = "settings"
		} else if s.adding {
			pageKey = "adding"
		} else if s.selection != "" {
			pageKey = "tracks-" + s.selection
		}
		page := ui.Column(c.Key("flyout-page-" + pageKey)).Grow(1).MinHeight(0).FillWidth().Clip()
		if !c.Preferences().ReduceMotion {
			x := float32(9)
			if pageKey == "playlists" {
				x = -9
			}
			if c.Direction() == ui.RightToLeft {
				x = -x
			}
			page.Transition(ui.ElementTransition{Duration: 200 * time.Millisecond, Enter: &ui.Motion{X: x, Opacity: .35}})
		}
		page.Children(func() {
			if s.options {
				a.taskbarFlyoutOptions(c, style)
			} else if s.selection != "" && !s.adding {
				a.taskbarFlyoutTracks(c, style, s.selection)
			} else {
				visible := entries
				if s.adding {
					visible = make([]taskbarPlaylistEntry, 0, len(entries))
					for _, p := range entries {
						if p.owned && tr != nil && p.local == tr.Local {
							visible = append(visible, p)
						}
					}
				}
				if len(visible) == 0 {
					ui.Column(c).Grow(1).Center().Children(func() { ui.Text(c, l10n.T("No playlists")).FontSize(13).TextColor(muted) })
				} else if a.settings.TaskbarFlyoutGrid && !s.adding {
					a.taskbarPlaylistGrid(c, visible, style)
				} else {
					rows := &s.playlistRows
					if s.adding {
						rows = &s.addRows
					}
					adding := s.adding
					rows.Key = func(i int) any {
						if i < 0 || i >= len(visible) {
							return ""
						}
						return visible[i].id
					}
					ui.List(c.Key("playlist-rows"), rows, len(visible), func(i int) {
						if i < 0 || i >= len(visible) {
							return
						}
						p := visible[i]
						row := ui.ButtonBase(c.Key(p.id)).Height(43).FillWidth().Gap(9).PaddingX(9).AlignItems(ui.Center).Radius(5).Label(p.name)
						if row.Hovered() {
							row.Background(ink.Alpha(.09))
						}
						row.Children(func() {
							a.taskbarPlaylistArt(c.Key("cover"), p, 80, 31, 4, style)
							metadataText(c, p.name).FontSize(13).SingleLine().MinWidth(0).Grow(1)
							if adding {
								identityIconAt(c, iconPlus, 14).TextColor(muted)
							} else if a.activeCollectionURI() == p.id {
								identityIconAt(c, iconListen, 15).TextColor(style.accent)
							} else if p.countKnown {
								ui.Textf(c, "%d", p.count).FontSize(11).TextColor(muted)
							} else {
								ui.Text(c, "\u2014").FontSize(11).TextColor(muted)
							}
						})
						if row.Clicked() {
							if adding {
								a.taskbarAddCurrent(p.id)
							} else {
								a.taskbarOpenPlaylist(p.id)
							}
						}
					}).Grow(1).MinHeight(0).Padding(3, 5).Gap(1)
				}
			}
		})
		ui.Box(c).Height(1).FillWidth().Background(ink.Alpha(.075))
		ui.Column(c.Key("flyout-player")).Shrink(0).Gap(4).Padding(9, 12, 8, 12).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				title, artist := l10n.T("Not playing"), ""
				if tr != nil {
					title, artist = tr.Name, tr.ArtistNames()
					cover := a.trackArtworkSource(tr)
					a.cover(c.Key("cover"), cover, 96, 39, 4)
				}
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					metadataText(c, title).FontSize(14).FontWeight(700).SingleLine()
					ui.Text(c, artist).SingleLine().FontSize(12).TextColor(muted)
				})
				if iconButton(c.Key("add-song"), iconPlus, 17, ink, l10n.T("Add to playlist")).Disabled(tr == nil || tr.Episode).Clicked() {
					s.adding = !s.adding
					s.options = false

				}
				if iconButton(c.Key("volume-button"), volumeIcon(a.volume), 15, ink, l10n.T("Volume")).Clicked() {
					s.volume = !s.volume
				}
			})
			if s.volume {
				ui.Row(c).Direction(ui.LeftToRight).AlignItems(ui.Center).Gap(8).Children(func() {
					a.volumeSlider(c, style.accent, muted.Alpha(.4), 180)
					ui.Textf(c, "%d%%", int(a.volume*100+.5)).FontSize(11).TextColor(muted)
				})
			}
			ui.Row(c).Direction(ui.LeftToRight).FillWidth().Children(func() {
				a.scrubber(c.Key("seek"), &s.scrub, muted.Alpha(.35), style.accent, 15, ui.Transparent).Direction(ui.LeftToRight).Grow(1).Disabled(tr == nil || pl.Duration() <= 0)
			})
			ui.Row(c).Direction(ui.LeftToRight).Justify(ui.SpaceBetween).Children(func() {
				ui.Text(c, clock(pl.Position())).FontSize(10).TextColor(muted)
				ui.Text(c, clock(pl.Duration())).FontSize(10).TextColor(muted)
			})
			a.transport(c, ink, muted, style.accent, 22)
		})
	})
	if pl.Playing() && !c.WindowHidden() {
		c.After(time.Second)
	}
	a.syncWindows()
}

func (a *app) taskbarFlyoutTracks(c *ui.Context, style taskbarStyle, id string) {
	s := &a.taskbarFlyout
	ink, muted := style.ink, style.ink.Alpha(.64)
	var tracks []spotify.Track
	var indexes []int
	if deviceFolderID(id) != "" {
		list := a.deviceFolderList(id)
		if list != nil {
			indexes = a.localViewIndexes(list)
			for _, i := range indexes {
				tracks = append(tracks, a.localTrack(a.localFiles.songs[i]))
			}
		}
	} else if p := a.playlists[id]; p != nil {
		tracks = p.Tracks
	} else if p := s.progress.partial; p != nil && p.ID == id {
		tracks = p.Tracks
	}
	if len(tracks) == 0 {
		text := "No songs in this collection."
		if s.loading == id {
			text = "Loading. [2]"
		} else if s.failed == id {
			text = "Could not load the playlist"
		}
		ui.Column(c).Grow(1).Center().Gap(8).Children(func() {
			ui.Text(c, l10n.T(text)).TextColor(muted)
			if s.failed == id && ui.Button(c, l10n.T("Retry")).Clicked() {
				a.taskbarOpenPlaylist(id)
			}
		})
		return
	}
	if s.loading == id || s.failed == id {
		ui.Row(c.Key("progress-status")).Padding(3, 8).AlignItems(ui.Center).Gap(8).Children(func() {
			if s.failed == id {
				ui.Text(c, l10n.T("Could not load the playlist")).FontSize(11).TextColor(muted).Grow(1)
				if ui.Button(c, l10n.T("Retry")).Clicked() {
					a.taskbarOpenPlaylist(id)
				}
			} else {
				ui.Text(c, l10n.T("Loading. [2]")).FontSize(11).TextColor(muted).Grow(1)
				if p := s.progress.partial; p != nil && p.TrackCount > 0 {
					ui.Textf(c, "%d / %d", len(tracks), p.TrackCount).FontSize(11).TextColor(muted)
				}
			}
		})
	}
	active := a.playbackPlayer().Current()
	s.trackRows.Key = func(i int) any { return i }
	ui.List(c.Key("track-rows"), &s.trackRows, len(tracks), func(i int) {
		if i < 0 || i >= len(tracks) {
			return
		}
		t := tracks[i]
		row := ui.ButtonBase(c.Key(i)).Height(42).FillWidth().PaddingX(7).Gap(8).AlignItems(ui.Center).Radius(5).Label(t.Name).Disabled(!t.Playable())
		selected := active != nil && active.ID == t.ID
		if selected || row.Hovered() {
			row.Background(ink.Alpha(.09))
		}
		row.Children(func() {
			ui.Box(c).Size(24, 28).Center().Children(func() {
				if selected {
					identityIconAt(c, iconListen, 14).TextColor(style.accent)
				} else {
					ui.Textf(c, "%d", i+1).FontSize(11).TextColor(muted)
				}
			})
			a.cover(c.Key("track-art"), a.trackArtworkSource(&t), 80, 32, 4)
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				metadataText(c, t.Name).FontSize(13).SingleLine()
				ui.Text(c, t.ArtistNames()).FontSize(11).SingleLine().TextColor(muted)
			})
			ui.Text(c, clock(t.Length())).TextColor(muted).FontSize(11)
		})
		if row.Clicked() {
			at := i
			if len(indexes) > i {
				at = indexes[i]
			}
			a.taskbarPlaySelected(id, at, false)
		}
	}).Grow(1).MinHeight(0).Padding(3, 4).Gap(1)
}

func (a *app) taskbarFlyoutOptions(c *ui.Context, style taskbarStyle) {
	ui.Scroll(c.Key("popup-settings")).Grow(1).MinHeight(0).Padding(12, 14).Gap(12).Children(func() {
		ui.Text(c, l10n.T("Appearance")).FontWeight(650).FontSize(13)
		labels, selected := taskbarFlyoutThemeChoices(a.settings.TaskbarTheme)
		if ui.Select(c.Key("popup-theme"), &selected, labels).FillWidth().Changed() {
			for i, label := range labels {
				if selected == label {
					a.settings.TaskbarTheme = taskbarThemes[i].id
					a.changed()
					break
				}
			}
		}
		ui.Text(c, l10n.T("Playlist layout")).FontWeight(650).FontSize(13)
		layout := l10n.T("List")
		if a.settings.TaskbarFlyoutGrid {
			layout = l10n.T("Grid")
		}
		if ui.Select(c.Key("popup-layout"), &layout, []string{l10n.T("List"), l10n.T("Grid")}).FillWidth().Changed() {
			a.settings.TaskbarFlyoutGrid = layout == l10n.T("Grid")
			a.taskbarFlyout.playlistRows = ui.ListState{}
			a.changed()
		}
		ui.Text(c, l10n.T("Theme colors")).FontWeight(650).FontSize(13)
		ui.Row(c).Wrap().Gap(6).Children(func() {
			for _, p := range taskbarPalettes[:7] {
				b := ui.ButtonBase(c.Key(p.id)).Size(31, 31).Radius(6).Background(ui.Hex(p.swatch)).Label(l10n.T(p.label)).Center()
				if a.settings.TaskbarPalette == p.id {
					b.Children(func() { identityIconAt(c, iconCheck, 17).TextColor(ui.Hex("#101010")) })
				}
				if b.Clicked() {
					a.settings.TaskbarPalette = p.id
					a.settings.TaskbarColor = ""
					a.changed()
				}
			}
		})
		if ui.Button(c, l10n.T("Open Vynero")).Clicked() {
			a.showMain()
		}
		if ui.Button(c, l10n.T("Taskbar player")).Clicked() {
			a.openTaskbarSettings()
		}
	})
}

type taskbarOccupiedSpan struct{ start, end int32 }

// Snap to the closest actual free slot when Explorer exposes its control
// bounds. With no trustworthy obstacle data, respect the requested position.
func taskbarSnapPosition(length, widget, target int32, occupied []taskbarOccupiedSpan) int32 {
	limit := max(0, length-widget)
	target = min(limit, max(0, target))
	spans := slices.Clone(occupied)
	sort.Slice(spans, func(i, j int) bool { return spans[i].start < spans[j].start })
	best, cost := target, int64(length)+1
	cursor := int32(0)
	consider := func(start, end int32) {
		if end-start < widget {
			return
		}
		p := min(end-widget, max(start, target))
		d := int64(p) - int64(target)
		if d < 0 {
			d = -d
		}
		if d < cost {
			best, cost = p, d
		}
	}
	for _, s := range spans {
		start, end := max(0, s.start), min(length, s.end)
		if end <= start {
			continue
		}
		consider(cursor, start)
		cursor = max(cursor, end)
	}
	consider(cursor, length)
	return best
}

func (a *app) dragTaskbarMedia(info ui.Element, vertical bool) bool {
	dx, dy, pressed := info.Dragged()
	delta := dx
	if vertical {
		delta = dy
	}
	if pressed && delta != 0 && a.taskbarWidget != nil {
		bar := taskbarHandleForDisplay(a.settings.TaskbarDisplay)
		bounds, ok := taskbarBounds(bar)
		if !ok {
			return false
		}
		actual, ok := taskbarBounds(a.taskbarWidget.NativeHandle())
		if !ok {
			return false
		}
		dpi, _, _ := taskbarDPI.Call(bar)
		if dpi == 0 {
			dpi = 96
		}
		length, widget := bounds.right-bounds.left, actual.right-actual.left
		if vertical {
			length, widget = bounds.bottom-bounds.top, actual.bottom-actual.top
		}
		if length > widget {
			if !a.taskbarMediaDrag {
				a.taskbarSnapEpoch++
				a.closeTaskbarFlyout()
				a.taskbarMediaDrag = true
			}
			position := min(100, max(0, a.settings.taskbarPositionValue()+float64(delta)*float64(dpi)/96*100/float64(length-widget)))
			a.settings.TaskbarFullPosition = &position
			a.placeTaskbarWidget()
		}
		return true
	}
	if !pressed && a.taskbarMediaDrag {
		a.taskbarMediaDrag = false
		a.settings.save()
		a.snapTaskbarMedia(vertical)
		return true
	}
	return a.taskbarMediaDrag
}

func (a *app) snapTaskbarMedia(vertical bool) {
	bar := taskbarHandleForDisplay(a.settings.TaskbarDisplay)
	b, ok := taskbarBounds(bar)
	if !ok || a.taskbarWidget == nil {
		return
	}
	actual, ok := taskbarBounds(a.taskbarWidget.NativeHandle())
	if !ok {
		return
	}
	length, widget := b.right-b.left, actual.right-actual.left
	if vertical {
		length, widget = b.bottom-b.top, actual.bottom-actual.top
	}
	if length <= widget {
		return
	}
	// The existing full-range setting remains available. Only snap on a
	// completed drag, to measured visible tray/task-group bounds.
	var spans []taskbarOccupiedSpan
	for _, class := range []string{"Start", "MSTaskSwWClass", "MSTaskListWClass", "TrayNotifyWnd", "ClockButton"} {
		child, _, _ := findTaskbarChild.Call(bar, 0, uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(class))), 0)
		r, ok := taskbarBounds(child)
		shown, _, _ := taskbarIsVisible.Call(child)
		if !ok || shown == 0 || !taskbarRectsOverlap(r, b) {
			continue
		}
		start, end := r.left-b.left, r.right-b.left
		if vertical {
			start, end = r.top-b.top, r.bottom-b.top
		}
		if end-start > length*4/5 {
			continue
		}
		spans = append(spans, taskbarOccupiedSpan{start - 4, end + 4})
	}
	target := int32(a.settings.taskbarPositionValue()*float64(length-widget)/100 + .5)
	snapped := taskbarSnapPosition(length, widget, target, spans)
	v := 100 * float64(snapped) / float64(length-widget)
	a.animateTaskbarSnap(v)
}

func (a *app) taskbarMediaMenu(m *ui.Menu) {
	if m.Item(l10n.T("Playlist player")).Icon(a.menuIcon(iconQueue)).Chosen() {
		a.toggleTaskbarFlyout()
	}
	if m.Item(l10n.T("Settings")).Icon(a.menuIcon(iconSettings)).Chosen() {
		a.openTaskbarSettings()
	}
	if m.Item(l10n.T("Open Vynero")).Icon(a.menuIcon(iconMini)).Chosen() {
		a.showMain()
	}
}
func (a *app) openTaskbarVolume() {
	if a.taskbarFlyout.win == nil {
		a.toggleTaskbarFlyout()
		a.taskbarFlyout.volume = true
	} else {
		a.taskbarFlyout.volume = !a.taskbarFlyout.volume
	}
	if a.taskbarFlyout.win != nil {
		a.taskbarFlyout.win.Invalidate()
	}
}

// A short, bounded native position-only ease. No redraw loop remains after
// snapping; a user drag, resize or setting change cancels the previous ease.
func (a *app) animateTaskbarSnap(target float64) {
	from := a.settings.taskbarPositionValue()
	if target-from < .15 && from-target < .15 {
		return
	}
	a.taskbarSnapEpoch++
	epoch := a.taskbarSnapEpoch
	started := time.Now()
	var step func()
	step = func() {
		if a.taskbarSnapEpoch != epoch || a.quitting || a.taskbarWidget == nil {
			return
		}
		t := min(1.0, float64(time.Since(started))/float64(180*time.Millisecond))
		rem := 1 - t
		value := from + (target-from)*(1-rem*rem*rem)
		a.settings.TaskbarFullPosition = &value
		a.placeTaskbarWidget()
		if t < 1 {
			time.AfterFunc(16*time.Millisecond, func() { mygo.RunOnMain(step) })
		} else {
			a.settings.save()
		}
	}
	step()
}
