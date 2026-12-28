package app

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/l10n"
)

// Separate device-library identities from provider artist IDs and accounts.
// The existing bounded, content-addressed appearance store keeps the icon
// in the local profile; source filenames never persist.
func localArtistIconKey(id string) string {
	s, ok := strings.CutPrefix(id, "artist:")
	if !ok || len(s) != 24 || strings.ToLower(s) != s {
		return ""
	}
	if _, err := hex.DecodeString(s); err != nil {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte("Vynero/local-artist/icon/v1\x00"+id)))
}

// Playlist IDs are generated 16-hex identifiers; keep their artwork keys
// separate from artists and all provider objects.
func localPlaylistIconKey(id string) string {
	if len(id) != 16 || strings.ToLower(id) != id {
		return ""
	}
	if _, err := hex.DecodeString(id); err != nil {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte("Vynero/local-playlist/cover/v1\x00"+id)))
}
func localCollectionIconKey(id string) string {
	if key := localArtistIconKey(id); key != "" {
		return key
	}
	return localPlaylistIconKey(id)
}
func (a *app) localCollectionExists(id string) bool {
	if localArtistIconKey(id) != "" {
		return a.localGroups()[id] != nil
	}
	return localPlaylistIconKey(id) != "" && a.localFiles.localList(id) != nil
}
func (a *app) localPlaylistDefaultArt(id string) string {
	q := &a.localFiles
	st := &q.catalog
	if st.coverCache == nil || st.coverRevision != q.revision {
		st.coverCache = make(map[string]string, len(st.lists))
		byPath := make(map[string]string, len(q.songs))
		for _, song := range q.songs {
			if song.artSource != "" {
				byPath[localPathKey(song.path)] = song.artSource
			}
		}
		for _, list := range st.lists {
			for _, path := range list.Paths {
				if source := byPath[localPathKey(path)]; source != "" {
					st.coverCache[list.ID] = source
					break
				}
			}
		}
		st.coverRevision = q.revision
	}
	return st.coverCache[id]
}

func (a *app) localArtistIcon(list *localPlaylist) string { return a.localCollectionArt(list) }

func (a *app) localCollectionArt(list *localPlaylist) string {
	if list == nil {
		return ""
	}
	fallback := list.artwork
	if fallback == "" && localPlaylistIconKey(list.ID) != "" {
		fallback = a.localPlaylistDefaultArt(list.ID)
	}
	if key := localCollectionIconKey(list.ID); key != "" {
		if pic := a.settings.appearances[key].Picture; pic != "" {
			source := appearancePrefix + pic
			if a.art != nil {
				if a.art.appearanceDir == "" {
					a.art.appearanceDir = appearanceDir(a.settings.path)
				}
				if a.art.badAppearances[source] {
					return fallback
				}
			}
			return source
		}
	}
	return fallback
}

func (a *app) changeLocalArtistIcon(id string) {
	st := &a.localFiles.catalog
	key := localCollectionIconKey(id)
	if key == "" || st.artistIconPicking || !a.localCollectionExists(id) {
		return
	}
	st.artistIconPicking = true
	path := a.settings.path
	requestAppearancePicture(a, func(b []byte, _ *ui.Bitmap, err error) {
		st.artistIconPicking = false
		if a.settings.path != path || !a.localCollectionExists(id) {
			return
		}
		if err != nil {
			a.localFiles.notice = "Choose a PNG or JPEG under 12 MB and 16 megapixels."
		} else if len(b) != 0 {
			if err := a.saveAppearance(key, collectionAppearance{}, b); err != nil {
				a.localFiles.notice = "Could not save appearance"
			} else {
				a.localFiles.notice = ""
			}
		}
		a.redraw()
	})
}

func (a *app) localArtistIconMenu(m *ui.Menu, id string) { a.localCollectionIconMenu(m, id) }

func (a *app) localCollectionIconMenu(m *ui.Menu, id string) {
	key := localCollectionIconKey(id)
	if key == "" {
		return
	}
	change, reset := "Customize artist icon", "Reset artist icon"
	if localPlaylistIconKey(id) != "" {
		change, reset = "Customize playlist cover", "Reset playlist cover"
	}
	if m.Item(l10n.T(change)).Icon(a.menuIcon(iconEdit)).Disabled(a.localFiles.catalog.artistIconPicking).Chosen() {
		a.changeLocalArtistIcon(id)
	}
	if a.settings.appearances[key].Picture != "" && m.Item(l10n.T(reset)).Icon(a.menuIcon(iconTrash)).Disabled(a.localFiles.catalog.artistIconPicking).Chosen() {
		if err := a.saveAppearance(key, collectionAppearance{}, nil); err != nil {
			a.localFiles.notice = "Could not save appearance"
		} else {
			a.localFiles.notice = ""
		}
		a.redraw()
	}
}

func (a *app) localArtistGrid(c *ui.Context, groups []*localPlaylist) {
	a.localCollectionGrid(c, groups, true)
}

func (a *app) localCollectionGrid(c *ui.Context, groups []*localPlaylist, artist bool) {
	p := a.pal
	width := max(float32(120), a.localContentWidth(c))
	cols := max(1, int((width+18)/166))
	// The root scroll builds all cards. Use measured visible bounds for art
	// demand so a big local library does not request all icons at once.
	w, h := c.Size()
	viewport := ui.Rect{W: w, H: h}
	ui.Grid(c.Key("local-collection-grid")).Columns(cols).GapX(18).GapY(24).Children(func() {
		for _, g := range groups {
			card := ui.ButtonBase(c.Key(g.ID)).Column().Padding(8).Gap(8).Radius(8).MinWidth(0).AlignItems(ui.Stretch).Border(1, p.hairline).Background(p.text.Alpha(.035)).
				Label(g.Name).FocusRing(true).PopoverMenu(func(m *ui.Menu) {
				a.localCollectionIconMenu(m, g.ID)
				if !artist {
					a.localPlaylistFolderMenu(m, g.ID)
				}
			}, a.frostedContextMenu())
			if card.Hovered() {
				a.glassHighlight(card, p.hover)
			}
			card.Children(func() {
				radius, glyph := float32(6), iconNote
				if artist {
					glyph = iconUser
				}
				art := ui.Box(c.Key("artist-art")).AspectRatio(1).Radius(radius).Background(p.hover).Center().Clip()
				art.Children(func() {
					source := a.localCollectionArt(g)
					if source == "" {
						identityIconAt(c, glyph, 40).TextColor(p.muted)
						return
					}
					bounds := art.Bounds()
					if !c.WindowHidden() && bounds.W <= 0 {
						c.AnimationFrame()
					}
					a.coverFillWithDemand(c.Key("artist-cover"), source, 320, radius, !c.WindowHidden() && sidebarArtworkVisible(bounds, viewport))
				})
				ui.Column(c.Key("artist-caption")).AlignItems(ui.Center).Gap(3).MinWidth(0).Children(func() {
					ui.Text(c, g.Name).FontWeight(650).FontSize(14).TextAlign(ui.Center).SingleLine().MinWidth(0)
					ui.Text(c, l10n.Count("songCount", len(g.Paths))).FontSize(12).TextColor(p.muted).SingleLine()
				})
			})
			if card.Clicked() {
				a.localFiles.catalog.editing = ""
				a.clearLocalSearch()
				a.goTo(route{page: pageLocalFiles, section: g.ID})
			}
		}
	})
}
