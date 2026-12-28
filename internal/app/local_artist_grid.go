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

func (a *app) localArtistIcon(list *localPlaylist) string {
	if list == nil {
		return ""
	}
	if key := localArtistIconKey(list.ID); key != "" {
		if pic := a.settings.appearances[key].Picture; pic != "" {
			source := appearancePrefix + pic
			if a.art != nil {
				if a.art.appearanceDir == "" {
					a.art.appearanceDir = appearanceDir(a.settings.path)
				}
				if a.art.badAppearances[source] {
					return list.artwork
				}
			}
			return source
		}
	}
	return list.artwork
}

func (a *app) changeLocalArtistIcon(id string) {
	st := &a.localFiles.catalog
	key := localArtistIconKey(id)
	if key == "" || st.artistIconPicking || a.localGroups()[id] == nil {
		return
	}
	st.artistIconPicking = true
	path := a.settings.path
	requestAppearancePicture(a, func(b []byte, _ *ui.Bitmap, err error) {
		st.artistIconPicking = false
		if a.settings.path != path || a.localGroups()[id] == nil {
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

func (a *app) localArtistIconMenu(m *ui.Menu, id string) {
	key := localArtistIconKey(id)
	if key == "" {
		return
	}
	if m.Item(l10n.T("Customize artist icon")).Icon(a.menuIcon(iconEdit)).Disabled(a.localFiles.catalog.artistIconPicking).Chosen() {
		a.changeLocalArtistIcon(id)
	}
	if a.settings.appearances[key].Picture != "" && m.Item(l10n.T("Reset artist icon")).Icon(a.menuIcon(iconTrash)).Disabled(a.localFiles.catalog.artistIconPicking).Chosen() {
		if err := a.saveAppearance(key, collectionAppearance{}, nil); err != nil {
			a.localFiles.notice = "Could not save appearance"
		} else {
			a.localFiles.notice = ""
		}
		a.redraw()
	}
}

func (a *app) localArtistGrid(c *ui.Context, groups []*localPlaylist) {
	p := a.pal
	width := max(float32(120), a.localContentWidth(c))
	cols := max(1, int((width+18)/166))
	// The root scroll builds all cards. Use measured visible bounds for art
	// demand so a big local library does not request all icons at once.
	w, h := c.Size()
	viewport := ui.Rect{W: w, H: h}
	ui.Grid(c.Key("local-artist-grid")).Columns(cols).GapX(18).GapY(24).Children(func() {
		for _, g := range groups {
			card := ui.ButtonBase(c.Key(g.ID)).Column().Padding(8).Gap(8).Radius(12).MinWidth(0).AlignItems(ui.Stretch).
				Label(g.Name).FocusRing(true).PopoverMenu(func(m *ui.Menu) { a.localArtistIconMenu(m, g.ID) }, a.frostedContextMenu())
			if card.Hovered() {
				a.glassHighlight(card, p.hover)
			}
			card.Children(func() {
				art := ui.Box(c.Key("artist-art")).AspectRatio(1).Radius(999).Background(p.hover).Center().Clip()
				art.Children(func() {
					source := a.localArtistIcon(g)
					if source == "" {
						identityIconAt(c, iconUser, 40).TextColor(p.muted)
						return
					}
					bounds := art.Bounds()
					if !c.WindowHidden() && bounds.W <= 0 {
						c.AnimationFrame()
					}
					a.coverFillWithDemand(c.Key("artist-cover"), source, 320, 999, !c.WindowHidden() && sidebarArtworkVisible(bounds, viewport))
				})
				ui.Column(c.Key("artist-caption")).AlignItems(ui.Center).Gap(3).MinWidth(0).Children(func() {
					ui.Text(c, g.Name).FontWeight(650).FontSize(14).TextAlign(ui.Center).SingleLine().MinWidth(0)
					ui.Text(c, l10n.Count("songCount", len(g.Paths))).FontSize(12).TextColor(p.muted).SingleLine()
				})
			})
			if card.Clicked() {
				a.localFiles.catalog.editing = ""
				a.goTo(route{page: pageLocalFiles, section: g.ID})
			}
		}
	})
}
