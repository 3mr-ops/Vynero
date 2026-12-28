package app

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/l10n"
)

const (
	localArtistsTab   = "browse-artists"
	localAlbumsTab    = "browse-albums"
	localPlaylistsTab = "browse-playlists"
)

func localLabelKey(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }
func (a *app) localGroupID(s localSong, artist bool) string {
	raw := localLabelKey(s.meta.Artist)
	prefix := "artist:"
	if !artist {
		prefix = "album:"
		raw = localLabelKey(cmp.Or(strings.TrimSpace(s.meta.AlbumArtist), s.meta.Artist)) + "\x00" + localLabelKey(s.meta.Album)
	}
	sum := sha256.Sum256([]byte(raw))
	return prefix + hex.EncodeToString(sum[:12])
}
func (a *app) localGroups() map[string]*localPlaylist {
	q := &a.localFiles
	st := &q.catalog
	if st.groups != nil && st.groupRev == q.revision {
		return st.groups
	}
	st.groups = map[string]*localPlaylist{}
	st.artists = nil
	st.albums = nil
	order := make([]int, len(q.songs))
	for i := range order {
		order[i] = i
	}
	slices.SortFunc(order, func(i, j int) int { return cmp.Compare(q.songs[i].id, q.songs[j].id) })
	for _, i := range order {
		s := q.songs[i]
		for _, artist := range []bool{true, false} {
			id := a.localGroupID(s, artist)
			g := st.groups[id]
			if g == nil {
				name := cmp.Or(strings.TrimSpace(s.meta.Album), l10n.T("Unknown album"))
				if artist {
					name = cmp.Or(strings.TrimSpace(s.meta.Artist), l10n.T("Unknown artist"))
				}
				g = &localPlaylist{ID: id, Name: name}
				if !artist {
					g.artistName = cmp.Or(strings.TrimSpace(s.meta.AlbumArtist), strings.TrimSpace(s.meta.Artist), l10n.T("Unknown artist"))
				}
				st.groups[id] = g
				if artist {
					st.artists = append(st.artists, g)
				} else {
					st.albums = append(st.albums, g)
				}
			}
			if g.artwork == "" {
				g.artwork = s.artSource
			}
			g.Paths = append(g.Paths, s.path)
		}
	}
	less := func(x, y *localPlaylist) int {
		return cmp.Or(strings.Compare(localLabelKey(x.Name), localLabelKey(y.Name)), strings.Compare(x.ID, y.ID))
	}
	slices.SortFunc(st.artists, less)
	slices.SortFunc(st.albums, less)
	st.groupRev = q.revision
	return st.groups
}
func (a *app) localPageList() *localPlaylist {
	id := a.route.section
	if id == "" {
		return nil
	}
	if strings.HasPrefix(id, "artist:") || strings.HasPrefix(id, "album:") {
		return a.localGroups()[id]
	}
	return a.localFiles.localList(id)
}
func (a *app) localTab() string {
	s := a.route.section
	switch {
	case s == localArtistsTab || strings.HasPrefix(s, "artist:"):
		return localArtistsTab
	case s == localAlbumsTab || strings.HasPrefix(s, "album:"):
		return localAlbumsTab
	case s == localPlaylistsTab || a.localFiles.localList(s) != nil:
		return localPlaylistsTab
	}
	return ""
}
func (a *app) localBrowseTabs(c *ui.Context) {
	ui.Row(c.Key("local-category-tabs")).Role(ui.RoleTabList).Label(l10n.T("Local files")).Gap(6).Wrap().Children(func() {
		for _, t := range []struct{ id, name string }{{"", "All local songs"}, {localArtistsTab, "Local artists"}, {localAlbumsTab, "Local albums"}, {localPlaylistsTab, "Local playlists"}} {
			current := t.id == a.localTab()
			tab := ui.ButtonBase(c.Key("local-tab-"+t.id)).Role(ui.RoleTab).Label(l10n.T(t.name)).AccessSelected(current).Padding(7, 12).Radius(12)
			if current {
				tab.Background(a.pal.accent.Alpha(.16))
			} else {
				tab.Background(a.pal.press)
			}
			tab.Children(func() { ui.Text(c, l10n.T(t.name)).FontWeight(650) })
			if tab.Clicked() {
				a.localFiles.catalog.editing = ""
				a.goTo(route{page: pageLocalFiles, section: t.id})
			}
		}
	})
}
func (a *app) localBrowseGroups(c *ui.Context) bool {
	q := &a.localFiles
	st := &q.catalog
	var groups []*localPlaylist
	switch a.route.section {
	case localArtistsTab:
		a.localGroups()
		groups = st.artists
	case localAlbumsTab:
		a.localGroups()
		groups = st.albums
	case localPlaylistsTab:
		if motionPrimaryButton(c.Key("new-list"), l10n.T("New local playlist")).Clicked() {
			st.dialog, st.draft, st.pendingPath = "new", "", ""
		}
		for i := range st.lists {
			groups = append(groups, &st.lists[i])
		}
	default:
		return false
	}
	if len(groups) == 0 {
		msg := "Choose local songs to get started."
		if a.route.section == localPlaylistsTab {
			msg = "Create a playlist, then choose songs from your local library."
		}
		ui.Text(c, l10n.T(msg)).TextColor(a.pal.muted)
		return true
	}
	for _, g := range groups {
		row := ui.ButtonBase(c.Key(g.ID)).FillWidth().Height(44).Gap(12).PaddingX(10).Radius(8).AlignItems(ui.Center).Label(g.Name)
		if row.Hovered() {
			row.Background(a.pal.hover)
		}
		row.Children(func() {
			identityIcon(c, folderIcon).Size(17, 17).TextColor(a.pal.muted)
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				ui.Text(c, g.Name).FontWeight(650).SingleLine()
				if g.artistName != "" {
					ui.Text(c, g.artistName).FontSize(12).TextColor(a.pal.muted).SingleLine()
				}
			})
			ui.Textf(c, "%d · %s", len(g.Paths), l10n.T("Songs")).TextColor(a.pal.muted).FontSize(12)
		})
		if row.Clicked() {
			st.editing = ""
			a.goTo(route{page: pageLocalFiles, section: g.ID})
		}
	}
	return true
}
