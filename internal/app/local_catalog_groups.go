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
func localNamedGroupID(prefix, raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return prefix + hex.EncodeToString(sum[:12])
}
func localArtistGroupID(name string) string {
	return localNamedGroupID("artist:", localLabelKey(name))
}
func (a *app) localGroupID(s localSong, artist bool) string {
	if artist {
		names := s.meta.ArtistNames()
		if len(names) != 0 {
			return localArtistGroupID(names[0])
		}
		return localArtistGroupID("")
	}
	return localNamedGroupID("album:", localLabelKey(cmp.Or(strings.TrimSpace(s.meta.AlbumArtist), s.meta.Artist))+"\x00"+localLabelKey(s.meta.Album))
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
		add := func(id, name, albumArtist string, isArtist bool) {
			g := st.groups[id]
			if g == nil {
				g = &localPlaylist{ID: id, Name: name, artistName: albumArtist}
				st.groups[id] = g
				if isArtist {
					st.artists = append(st.artists, g)
				} else {
					st.albums = append(st.albums, g)
				}
			}
			if g.artwork == "" {
				g.artwork = s.artSource
			}
			if len(g.Paths) == 0 || g.Paths[len(g.Paths)-1] != s.path {
				g.Paths = append(g.Paths, s.path)
			}
		}
		names := s.meta.ArtistNames()
		if len(names) == 0 {
			add(localArtistGroupID(""), l10n.T("Unknown artist"), "", true)
		} else {
			for _, name := range names {
				add(localArtistGroupID(name), name, "", true)
			}
		}
		add(a.localGroupID(s, false), cmp.Or(strings.TrimSpace(s.meta.Album), l10n.T("Unknown album")), cmp.Or(strings.TrimSpace(s.meta.AlbumArtist), strings.TrimSpace(s.meta.Artist), l10n.T("Unknown artist")), false)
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
		for i := range st.lists {
			groups = append(groups, &st.lists[i])
		}
	default:
		return false
	}
	groups = a.localSearchGroups(groups)
	if len(groups) == 0 {
		if a.localSearchActive() {
			ui.Text(c, l10n.T("No matching local collections.")).TextColor(a.pal.muted)
			return true
		}
		msg := "Choose local songs to get started."
		if a.route.section == localPlaylistsTab {
			msg = "Create a playlist, then choose songs from your local library."
		}
		ui.Text(c, l10n.T(msg)).TextColor(a.pal.muted)
		return true
	}
	if a.route.section == localArtistsTab || a.route.section == localPlaylistsTab {
		a.localCollectionGrid(c, groups, a.route.section == localArtistsTab)
		return true
	}

	shape := a.localShape()
	w, h := c.Size()
	viewport := ui.Rect{W: w, H: h}
	for _, g := range groups {
		row := ui.ButtonBase(c.Key(g.ID)).FillWidth().Height(shape.row).Gap(shape.gap).PaddingX(shape.inset).Radius(shape.edge).FocusRing(true).AlignItems(ui.Center).Label(g.Name)
		if row.Hovered() {
			row.Background(a.pal.hover)
		}
		row.Children(func() {
			if g.artwork != "" {
				size := min(float32(42), shape.row-10)
				box := ui.Box(c.Key("local-album-art")).Size(size, size).Shrink(0).Radius(shape.radius).Clip()
				b := box.Bounds()
				if !c.WindowHidden() && b.W <= 0 {
					c.AnimationFrame()
				}
				box.Children(func() {
					a.coverFillWithDemand(c, g.artwork, 96, shape.radius, !c.WindowHidden() && sidebarArtworkVisible(b, viewport))
				})
			} else {
				identityIcon(c, folderIcon).Size(17, 17).TextColor(a.pal.muted)
			}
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
			a.clearLocalSearch()
			a.goTo(route{page: pageLocalFiles, section: g.ID})
		}
	}
	return true
}
