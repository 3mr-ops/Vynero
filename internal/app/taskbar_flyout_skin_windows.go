//go:build windows

package app

import (
	"github.com/egoist/mygo/ui"
	"vinyl/internal/l10n"
	"vinyl/internal/spotify"
)

// A flyout is a single extension of the strip, never three independent strips.
// A readable, mostly opaque base remains even for transparent widget skins.
func drawTaskbarFlyoutSurface(p *ui.Painter, r ui.Rect, appearance string, style taskbarStyle, radius float32) {
	p.Fill(r, style.body, radius)
	p.Clip(r, radius, func() {
		switch appearance {
		case "clear", "paper", "matte-frost", "theme-frosted":
			p.FillGradient(r, ui.LinearGradient{Angle: 145, From: style.surface, To: style.body, Oklab: true}, 0)
		default:
			drawTaskbarSurface(p, r, appearance, style, radius)
		}
		// A subtle reflection of the current accent connects the panel to the
		// strip without tinting every row or making the background a solid block.
		p.FillRadialGradient(r, ui.RadialGradient{Center: ui.Point{X: .98, Y: .88}, Radius: max(r.W*.78, r.H*.42), Stops: []ui.GradientStop{{Color: style.accent.Alpha(.12), At: 0}, {Color: style.accent.Alpha(0), At: 1}}, Oklab: true}, 0)
		// More restrained than the miniature strip, with a coherent tonal field
		// underneath the list and both control areas.
		p.FillGradient(r, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: style.body.Alpha(.12), At: 0}, {Color: style.body.Alpha(.40), At: .48}, {Color: style.body.Alpha(.12), At: 1},
		}, Oklab: true}, 0)
	})
	p.Stroke(r, style.edge.Alpha(.72), radius, .8)
}

func taskbarFlyoutThemeChoices(current string) ([]string, string) {
	labels := make([]string, len(taskbarThemes))
	counts := map[string]int{}
	for _, t := range taskbarThemes {
		counts[l10n.T(t.label)]++
	}
	for i, t := range taskbarThemes {
		label := l10n.T(t.label)
		if counts[label] > 1 {
			if _, modern := taskbarConcept(t.id); !modern {
				label += " · " + l10n.T("Classic")
			}
		}
		labels[i] = label
	}
	selected := labels[0]
	for i, t := range taskbarThemes {
		if t.id == current {
			selected = labels[i]
			break
		}
	}
	return labels, selected
}

// A compact three-up grid at the normal popup width. Keep each label in
// the same 1:1 column as its cover, even with missing metadata or RTL text.
func taskbarGridMetrics(w float32) (cols int, size float32) {
	cols = 2
	if w >= 300 {
		cols = 3
	}
	size = min(92, max(58, (w-32-float32(cols-1)*6)/float32(cols)-8))
	return
}

func (a *app) taskbarPlaylistGrid(c *ui.Context, entries []taskbarPlaylistEntry, style taskbarStyle) {
	s := &a.taskbarFlyout
	w, _ := c.Size()
	cols, size := taskbarGridMetrics(w)
	cardWidth := size + 8
	rows := &s.playlistRows
	rows.Key = func(i int) any {
		if cols*i < len(entries) {
			return entries[cols*i].id
		}
		return ""
	}
	ui.List(c.Key("playlist-grid"), rows, (len(entries)+cols-1)/cols, func(i int) {
		ui.Row(c.Key(i)).Height(size + 44).FillWidth().Gap(6).AlignItems(ui.Start).Justify(ui.SpaceBetween).Children(func() {
			for j := 0; j < cols; j++ {
				n := cols*i + j
				if n >= len(entries) {
					ui.Box(c).Width(cardWidth).Shrink(0)
					continue
				}
				p := entries[n]
				card := ui.ButtonBase(c.Key(p.id)).Column().Width(cardWidth).Height(size + 44).Shrink(0).MinWidth(0).Radius(7).Padding(4).Gap(3).AlignItems(ui.Start).Justify(ui.Start).Label(p.name)
				if card.Hovered() || a.activeCollectionURI() == p.id {
					card.Background(style.ink.Alpha(.08))
				}
				card.Children(func() {
					a.taskbarPlaylistArt(c.Key("grid-art"), p, 160, size, 6, style)
					metadataText(c, p.name).FontSize(11).SingleLine().MinWidth(0).Width(size).TextAlign(ui.Start)
					count := ui.Textf(c, "%d", p.count).Width(size).TextAlign(ui.Start).FontSize(10).TextColor(style.ink.Alpha(.62))
					if !p.countKnown {
						count.Opacity(0).AccessHidden(true)
					}
				})
				if card.Clicked() {
					a.taskbarOpenPlaylist(p.id)
				}
			}
		})
	}).Grow(1).MinHeight(0).Padding(4, 8).Gap(4)
}

// Liked Songs uses the exact same built-in violet/mint heart cover as the
// main library, rather than expecting an image URL from the provider.
func (a *app) taskbarPlaylistArt(c *ui.Context, p taskbarPlaylistEntry, px int, size, radius float32, style taskbarStyle) {
	if p.id == spotify.LikedURI {
		ui.Box(c).Size(size, size).Shrink(0).Radius(radius).Clip().Children(func() { likedArt(c, radius, size*.43) })
		return
	}
	a.cover(c, p.art, px, size, radius).Background(style.ink.Alpha(.045))
}
