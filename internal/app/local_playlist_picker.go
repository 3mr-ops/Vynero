package app

import (
	"github.com/egoist/mygo/ui"
	"vinyl/internal/l10n"
)

// Separate from browsing search: opening or dismissing the picker must not
// change the playlist's visible rows or queue. UI-local state dies on close.
type localSongPicker struct {
	search      localLibrarySearch
	rows        ui.ListState
	indexes     []int
	member      map[string]bool
	revision    uint64
	query, sort string
}

func (a *app) localPlaylistAddSongs(c *ui.Context, playlist *localPlaylist) {
	q, p := &a.localFiles, a.pal
	open := true
	ui.DialogBase(c.Key("pick-songs-"+playlist.ID), &open, func(back, panel ui.Element) {
		state := ui.Local(panel, "song-picker", func() localSongPicker { return localSongPicker{} })
		w, h := c.Size()
		back.Background(ui.RGBA(0, 0, 0, .55))
		panel.Width(min(500, max(160, w-32))).Padding(16).Radius(14).Gap(8).Background(p.sidebar).Border(1, p.hairline)
		a.localDialogSkin(c, panel)
		p.identityHeading(c, ui.Text(c, l10n.T("Add songs")), 22, 700).Role(ui.RoleHeading).Level(2)
		ui.Text(c, playlist.Name).SingleLine().FontSize(13).TextColor(p.muted)
		label := l10n.T("Search songs and artists")
		a.localSearchSkin(c, ui.TextInput(c.Key("find"), &state.search.query).Label(label).Placeholder(label).MaxLength(160).FillWidth().AutoFocus())
		if state.member == nil || state.revision != q.revision || state.query != state.search.query || state.sort != q.catalog.sort {
			if state.query != state.search.query {
				state.rows.ScrollTo(0, ui.Start)
			}
			state.search.compile()
			state.indexes = state.indexes[:0]
			for _, i := range a.localViewIndexes(nil) {
				if len(state.search.terms) == 0 || state.search.matches(localSearchSongDoc(q.songs[i])) {
					state.indexes = append(state.indexes, i)
				}
			}
			state.member = make(map[string]bool, len(playlist.Paths))
			for _, path := range playlist.Paths {
				state.member[localPathKey(path)] = true
			}
			state.revision, state.query, state.sort = q.revision, state.search.query, q.catalog.sort
		}
		if len(state.indexes) == 0 {
			msg := "No matching local songs."
			if len(q.songs) == 0 {
				msg = "Import songs into your local library first."
			}
			ui.Text(c, l10n.T(msg)).PaddingY(15).TextColor(p.muted)
		} else {
			state.rows.Key = func(i int) any { return q.songs[state.indexes[i]].id }
			ui.List(c.Key("results"), &state.rows, len(state.indexes), func(i int) {
				s := q.songs[state.indexes[i]]
				tr := a.localTrack(s)
				added := state.member[localPathKey(s.path)]
				action, icon, col := l10n.T("Add to playlist"), iconPlus, p.text
				if added {
					action, icon, col = l10n.T("Already in playlist"), iconCheck, p.accent
				}
				button := ui.ButtonBase(c.Key(s.id)).Row().FillWidth().Height(a.localShape().row).Gap(10).PaddingX(6).Radius(7).AlignItems(ui.Center).
					Label(action + ": " + tr.Name).Description(tr.ArtistNames()).FocusRing(true).Disabled(added).DimDisabled(false)
				if !added && (button.Hovered() || button.FocusVisible()) {
					button.Background(p.hover)
				}
				button.Children(func() {
					a.cover(c.Key("art"), tr.Album.PicURL, 80, 36, a.localShape().radius)
					ui.Column(c).Grow(1).MinWidth(0).AlignItems(ui.Start).Gap(2).Children(func() {
						ui.Text(c, tr.Name).SingleLine().FontSize(14).FontWeight(620).TextColor(p.text)
						ui.Text(c, tr.ArtistNames()).SingleLine().FontSize(12).TextColor(p.muted)
					})
					ui.Box(c).Size(28, 28).Center().Radius(min(4, a.localShape().radius)).Border(1, col.Alpha(.4)).Children(func() {
						identityIconAt(c, icon, 15).TextColor(col).AccessHidden(true)
					})
				})
				if !added && button.Clicked() {
					a.setLocalMembership(playlist, s.path, true)
				}
			}).FillWidth().Height(min(float32(len(state.indexes))*a.localShape().row, min(340, max(52, h-200))))
		}
		ui.Divider(c).Background(p.hairline)
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Text(c, l10n.Count("songCount", len(playlist.Paths))).TextColor(p.muted).FontSize(12).Grow(1)
			if motionPrimaryButton(c.Key("done"), l10n.T("Done")).Clicked() {
				open = false
			}
		})
	})
	if !open {
		q.catalog.editing = ""
	}
}
