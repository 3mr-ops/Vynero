package app

import (
	"github.com/egoist/mygo/ui"
	"vinyl/internal/l10n"
)

var localLibraryViews = [...]struct{ id, short, label string }{
	{"", "Songs", "All local songs"}, {localArtistsTab, "Artists", "Local artists"},
	{localAlbumsTab, "Albums", "Local albums"}, {localPlaylistsTab, "Playlists", "Local playlists"},
}

// Keep browsing and importing visible. Sampling a model, changing playback
// behavior and clearing the queue are occasional actions, not library navigation.
func (a *app) localLibraryHeader(c *ui.Context, list *localPlaylist) {
	p, q := a.pal, &a.localFiles
	title := l10n.T("Local files")
	if list != nil {
		title = list.Name
	}
	h := ui.Row(c.Key("library-header")).FillWidth().AlignItems(ui.Center).Gap(12).Margin(0, 0, 12, 0)
	a.localHeadingSurface(c, h)
	h.Children(func() {
		if list != nil && a.localContentWidth(c) >= 500 {
			source := a.localCollectionArt(list)
			radius := float32(8)
			if localArtistIconKey(list.ID) != "" {
				radius = 6
			}
			if source != "" {
				a.cover(c.Key("group-art"), source, 192, 60, radius)
			} else if localArtistIconKey(list.ID) != "" {
				ui.Box(c.Key("group-icon")).Size(60, 60).Radius(6).Background(p.hover).Center().Children(func() {
					identityIconAt(c, iconUser, 26).TextColor(p.muted)
				})
			}
		}
		ui.Column(c.Key("heading")).Grow(1).MinWidth(0).Gap(3).Children(func() {
			ui.Text(c, l10n.T("ON THIS DEVICE")).FontSize(11).FontWeight(650).LetterSpacing(.5).TextColor(p.muted).SingleLine()
			head := p.identityHeading(c, ui.Text(c, title).LetterSpacing(-.5).SingleLine(), 29, 700).Role(ui.RoleHeading).Level(1)
			if a.carbonActive() {
				carbonDisplay(c, head, title, 30)
			}
		})
		add := a.localToolButton(c.Key("add"), "Add music", iconPlus, true, a.localContentWidth(c) >= 405).Disabled(q.picking).Description(l10n.T("Your music stays on this device. Add WAV, MP3 or FLAC files, or choose a folder."))
		add.PopoverMenuButton(func(m *ui.Menu) {
			if m.Item(l10n.T("Add local songs")).Icon(a.menuIcon(iconNote)).Chosen() {
				a.addLocalSongs()
			}
			if m.Item(l10n.T("Add music folder")).Icon(a.menuIcon(folderIcon)).Chosen() {
				a.addLocalFolder(a.route.section)
			}
		}, a.localMenuStyle(c))
		more := a.localToolButton(c.Key("more"), "Library options", iconMore, false, false)
		more.PopoverMenuButton(func(m *ui.Menu) {
			if list != nil && localCollectionIconKey(list.ID) != "" {
				a.localCollectionIconMenu(m, list.ID)
				m.Separator()
			}
			if list != nil && q.localList(list.ID) != nil {
				a.localPlaylistFolderMenu(m, list.ID)
				if m.Item(l10n.T("Rename playlist")).Icon(a.menuIcon(iconEdit)).Chosen() {
					q.catalog.dialog, q.catalog.draft = "rename", list.Name
				}
				if m.Item(l10n.T("Delete playlist")).Icon(a.menuIcon(iconTrash)).Danger().Chosen() {
					q.catalog.dialog = "delete"
				}
				m.Separator()
			}
			if _, selected := q.selected(); selected && q.active {
				if m.Item(l10n.T("Open Now Playing")).Icon(a.menuIcon(iconPlay)).Chosen() {
					a.nowPlaying = true
				}
				if m.Item(l10n.T("Back to streaming")).Icon(a.menuIcon(iconQueue)).Chosen() {
					a.leaveLocalPresentation()
				}
				m.Separator()
			}
			if m.Item(l10n.T("Playback options")).Icon(a.menuIcon(iconSettings)).Chosen() {
				q.catalog.dialog = "tools"
			}
			if crossfadeHere {
				if m.Item(l10n.T("Try Adaptive Transition")).Icon(a.menuIcon(iconShuffle)).Chosen() {
					a.openModelWorkbench(false, -1)
				}
				if m.Item(l10n.T("Try Karaoke")).Icon(a.menuIcon(iconLyrics)).Chosen() {
					a.openModelWorkbench(true, -1)
				}
			}
			m.Separator()
			if m.Item(l10n.T("Clear local queue")).Icon(a.menuIcon(iconQueue)).Disabled(!q.active && q.current < 0 && !q.catalog.scoped).Chosen() {
				q.catalog.dialog = "clear-queue"
			}
		}, a.localMenuStyle(c))
	})
}

func (a *app) localContentWidth(c *ui.Context) float32 {
	w, _ := c.Size()
	return w - a.sidebarSize() - a.materialCompanion.width - 2*pagePad
}

func (a *app) localToolButton(c *ui.Context, key string, icon *ui.SVG, primary, text bool) ui.Element {
	p, label := a.pal, l10n.T(key)
	b := ui.ButtonBase(c).Row().AlignItems(ui.Center).Justify(ui.Center).Height(34).PaddingX(9).Gap(6).Shrink(0).Radius(8).FocusRing(true).Label(label).Tooltip(label)
	fg, bg := p.text, ui.Transparent
	if primary {
		bg, fg = p.text, p.bg
	}
	if b.Hovered() || b.Pressed() {
		if primary {
			bg = p.text.Mix(p.bg, .15)
		} else {
			bg = p.hover
		}
	}
	if m := p.identity; m != nil {
		b.Radius(m.controlRadius)
		if primary {
			bg, fg = m.selected, m.onSelected
			if b.Hovered() {
				bg = bg.Mix(fg, .12)
			}
		}
		if a.pixelThemeActive() {
			a.pixelNavPlate(c, b, bg, primary)
		} else if a.y2kActive() {
			if !primary && bg == ui.Transparent {
				bg = m.raised
			}
			a.y2kWindow(c, b, bg)
		}
	}
	if c.Preferences().HighContrast {
		b.Border(1, p.text)
	}
	b.Background(bg).Children(func() {
		identityIconAt(c.Key("icon"), icon, 16).TextColor(fg).AccessHidden(true)
		if text {
			ui.Text(c.Key("label"), label).SingleLine().FontSize(13).FontWeight(650).TextColor(fg).AccessHidden(true)
			if primary {
				identityIconAt(c.Key("down"), iconDown, 11).TextColor(fg).AccessHidden(true)
			}
		}
	})
	return b
}

func (a *app) localMenuStyle(c *ui.Context) ui.PopoverMenuButtonOptions {
	o := ui.PopoverMenuButtonOptions{At: ui.AnchorBottomEnd, Self: ui.AnchorTopEnd}
	if !c.Preferences().HighContrast {
		o.Panel = func(e ui.Element) {
			r := float32(10)
			if a.y2kActive() {
				r = 4
			}
			e.MinWidth(180).Padding(5).Radius(r).Background(a.pal.sidebar).Border(1, a.pal.hairline)
			a.localDialogSkin(c, e)
			e.Padding(5)
		}
		o.Item = func(e ui.Element) { e.MinHeight(32).Radius(6) }
	}
	return o
}

func (a *app) openLocalTab(id string) {
	a.localFiles.catalog.editing = ""
	a.goTo(route{page: pageLocalFiles, section: id})
}

func (a *app) localLibraryNav(c *ui.Context, list *localPlaylist) {
	p, st, current := a.pal, &a.localFiles.catalog, a.localTab()
	ui.Row(c.Key("library-nav")).FillWidth().AlignItems(ui.Center).Gap(3).Children(func() {
		if a.localContentWidth(c) < 465 {
			chosen := localLibraryViews[0]
			for _, t := range localLibraryViews {
				if t.id == current {
					chosen = t
					break
				}
			}
			b := a.localToolButton(c.Key("compact-tabs"), chosen.short, iconDown, false, true).Label(l10n.T("Library view"))
			b.PopoverMenuButton(func(m *ui.Menu) {
				for _, t := range localLibraryViews {
					if m.Item(l10n.T(t.label)).Radio(t.id == current).Chosen() {
						a.openLocalTab(t.id)
					}
				}
			}, a.localMenuStyle(c))
		} else {
			ui.Row(c.Key("tabs")).Role(ui.RoleTabList).Label(l10n.T("Library view")).Gap(4).Children(func() {
				for _, t := range localLibraryViews {
					on := t.id == current
					tab := ui.ButtonBase(c.Key(t.id+"-tab")).Column().Gap(4).Padding(5, 8, 0, 8).AlignItems(ui.Center).Role(ui.RoleTab).Label(l10n.T(t.label)).AccessSelected(on).FocusRing(true).Radius(4)

					fg, mark := p.muted, ui.Transparent
					if on {
						fg, mark = p.text, p.accent
					}
					identityTab := p.identity != nil
					if identityTab {
						m := p.identity
						fill := ui.Transparent
						if on {
							fill, fg = m.selected, m.onSelected
						} else if tab.Hovered() {
							fill = p.hover
						}
						tab.Padding(4, 8).Radius(m.chipRadius).Background(fill)
						if a.pixelThemeActive() {
							a.pixelNavPlate(c, tab, fill, on)
						}
						if a.y2kActive() {
							if !on {
								fill = m.raised
							}
							a.y2kWindow(c, tab, fill)
						}
						if a.materialTheme() {
							a.materialSettingsTab(c, tab, on, fill)
						}
						if a.pal.liquidGlassSelected() && on && !c.Preferences().HighContrast {
							a.frostedAppChoice(tab, p, fill, true)
							fg = p.text
						}
					} else if tab.Hovered() {
						tab.Background(p.hover)
					}
					if on && c.Preferences().HighContrast {
						tab.Border(1, fg)
					}
					tab.Children(func() {
						ui.Text(c, l10n.T(t.short)).FontSize(14).FontWeight(620).SingleLine().TextColor(fg).AccessHidden(true)
						if !identityTab {
							ui.Box(c).FillWidth().Height(2).Radius(1).Background(mark).AccessHidden(true)
						}
					})
					if tab.Clicked() {
						a.openLocalTab(t.id)
					}
				}
			})
		}
		ui.Spacer(c)
		if a.localContentWidth(c) >= 760 {
			a.localSearchField(c, false)
		}
		if a.route.section == localPlaylistsTab {
			if a.localToolButton(c.Key("new-list"), "New local playlist", iconPlus, false, a.localContentWidth(c) >= 600).Clicked() {
				st.dialog, st.draft, st.pendingPath = "new", "", ""
			}
		}
		if a.route.section == "" || list != nil {
			sort := a.localToolButton(c.Key("sort"), "Sort by", iconSort, false, a.localContentWidth(c) >= 600).Label(l10n.T("Sort local songs"))
			sort.PopoverMenuButton(func(m *ui.Menu) {
				for i, key := range localSortIDs {
					if m.Item(l10n.T(localSortLabels[i])).Radio(st.sort == key || (i == 0 && st.sort == "")).Chosen() && st.sort != key {
						st.sort = key
						a.saveLocalCatalog()
					}
				}
			}, a.localMenuStyle(c))
		}
	})
	if a.localContentWidth(c) < 760 {
		a.localSearchField(c, true)
	}
	ui.Divider(c.Key("nav-divider")).Background(p.hairline).Margin(0, 0, 6, 0)
}

func (a *app) localPlaybackOptions(c *ui.Context, open *bool) {
	q := &a.localFiles
	ui.Text(c, l10n.T("Playback options")).FontSize(20).FontWeight(700)
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
		ui.Text(c, l10n.T("Adaptive Transition")).Grow(1).FontSize(16).FontWeight(650)
		if ui.Switch(c.Key("adaptive"), &q.mixEnabled).Label(l10n.T("Adaptive Transition")).Disabled(q.mixing).Changed() {
			a.setLocalAdaptiveTransition(q.mixEnabled)
		}
	})
	ui.Text(c, l10n.T("Models prepare an actual beat-aligned transition on selected local tracks. If alignment is unreliable, original tracks play normally.")).TextColor(a.pal.muted).FontSize(13)
	if q.mixStatus != "" {
		ui.Text(c, l10n.T(q.mixStatus)).FontSize(13)
	}
	if a.modelPacks.notice != "" {
		ui.Text(c, l10n.T(a.modelPacks.notice)).TextColor(a.pal.muted).FontSize(13)
	}
	if !a.modelPacks.mixReady {
		if motionButton(c.Key("models"), l10n.T("Check model status")).Disabled(a.modelPacks.operation != "" || q.planning).Clicked() {
			a.modelCommand("status", "")
		}
	}
	if crossfadeHere {
		ui.Divider(c.Key("karaoke-divider")).Background(a.pal.hairline)
		ui.Row(c.Key("karaoke-option")).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
				ui.Text(c, l10n.T("Karaoke")).FontSize(15).FontWeight(650)
				ui.Text(c, l10n.T("Preview vocals and accompaniment from a local song.")).FontSize(12).TextColor(a.pal.muted)
			})
			if motionButton(c.Key("open-karaoke"), l10n.T("Open Karaoke")).Clicked() {
				*open = false
				a.openModelWorkbench(true, -1)
			}
		})
	}

	if motionPrimaryButton(c.Key("done"), l10n.T("Done")).Clicked() {
		*open = false
	}
}
