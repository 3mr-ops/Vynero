package app

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"vinyl/internal/l10n"
)

// Device media uses the same identity primitives as Home and Library. Geometry
// is per family; navigation, artwork demand, and the underlying data are shared.
type localShape struct{ gap, step, inset, radius, row, edge float32 }

func (a *app) localShape() localShape {
	switch {
	case a.pixelThemeActive():
		return localShape{8, 148, 5, 1, 46, 1}
	case a.carbonActive():
		return localShape{10, 174, 6, 6, 50, 16}
	case a.y2kActive():
		return localShape{9, 150, 4, 2, 47, 4}
	case a.chromeActive():
		return localShape{12, 160, 6, 5, 51, 9}
	case a.materialTheme():
		return localShape{14, 184, 9, 7, 60, 21}
	case a.pal.liquidGlassSelected():
		return localShape{15, 178, 7, 7, 56, 19}
	case a.settings.AppTheme == "signal":
		return localShape{10, 174, 6, 4, 52, 10}
	case a.settings.AppTheme == "midnight":
		return localShape{9, 154, 6, 5, 48, 8}
	case a.settings.AppTheme == "blue-hour":
		return localShape{15, 170, 4, 6, 54, 10}
	case a.settings.AppTheme == "velvet-room":
		return localShape{18, 190, 10, 7, 59, 15}
	default:
		return localShape{16, 166, 7, 6, 55, 8}
	}
}

// A header can be a cartridge readout, workstation caption strip, glass pane,
// tonal shelf, editorial masthead, or simply type on the page.
func (a *app) localHeadingSurface(c *ui.Context, h ui.Element) {
	p := a.pal
	switch {
	case a.pixelThemeActive():
		a.pixelFrame(c, h.Padding(9, 12), p.identity.nowPlaying, true)
	case a.carbonActive():
		a.carbonSheet(c, h.Padding(12, 15), p.sidebar, 20)
	case a.y2kActive():
		a.y2kWindow(c, h.Padding(8, 10), y2kCaptionColor(y2kAqua))
	case a.chromeActive():
		h.Padding(9, 12).Radius(10).Background(p.sidebar)
		chromeTrim(h, 10, c.Preferences().HighContrast)
	case p.liquidGlassSelected():
		a.frostedAppPane(h.Padding(12, 15), p.sidebar, 20, frostedAppPanel)
	case a.materialTheme():
		a.materialContainer(c, h.Padding(14, 18), a.materialTone(materialContainerLow), 24)
	case a.settings.AppTheme == "signal":
		h.Padding(9, 14).BorderWidth(0, 0, 3, 0).BorderColor(p.accent).Background(p.sidebar)
	case a.settings.AppTheme == "midnight":
		h.Padding(9, 12).Background(p.sidebar).Radius(8).Border(1, p.hairline)
	case a.settings.AppTheme == "blue-hour":
		h.Padding(7, 4).BorderWidth(0, 0, 1, 0).BorderColor(p.accent.Alpha(.48))
	case a.settings.AppTheme == "velvet-room":
		h.Padding(13, 15).Radius(12).Background(p.sidebar)
	}
}

func (a *app) localCardSurface(c *ui.Context, e ui.Element, s localShape) {
	p := a.pal
	bed := p.sidebar
	if e.Hovered() || e.FocusVisible() {
		bed = bed.Mix(p.text, .09)
	}
	e.Radius(s.edge)
	switch {
	case a.pixelThemeActive():
		a.pixelFrame(c, e, bed, true)
	case a.carbonActive():
		a.carbonSheet(c, e, bed, s.edge)
	case a.y2kActive():
		a.y2kWindow(c, e, bed)
	case a.chromeActive():
		e.Background(bed)
		chromeTrim(e, s.edge, c.Preferences().HighContrast)
	case p.liquidGlassSelected():
		a.liquidSurface(e, bed, s.edge, liquidTile) // repeated tiles never sample the backdrop
	case a.materialTheme():
		a.materialContainer(c, e, a.materialTone(materialContainerHigh).Mix(bed, .22), s.edge)
	case a.settings.AppTheme == "signal":
		e.Background(bed).BorderWidth(0, 0, 2, 0).BorderColor(p.accent)
	case a.settings.AppTheme == "blue-hour":
		e.BorderWidth(0, 0, 1, 0).BorderColor(p.hairline)
		if e.Hovered() {
			e.Background(bed)
		}
	case a.settings.AppTheme == "velvet-room":
		e.Background(bed).Border(1, p.accent.Alpha(.25))
	case a.settings.AppTheme == "midnight":
		e.Background(bed).Border(1, p.hairline)
	default:
		if e.Hovered() {
			e.Background(bed)
		} else {
			e.Background(ui.Transparent)
		}
	}
	if c.Preferences().HighContrast {
		e.Border(1, p.text)
	}
}

func (a *app) localCardCaption(c *ui.Context, name string, n, index int) {
	p := a.pal
	count := l10n.Count("songCount", n)
	centered := a.settings.AppTheme == "velvet-room"
	cap := ui.Column(c.Key("caption")).Gap(3).MinWidth(0).Padding(3, 5, 5, 5)
	if centered {
		cap.AlignItems(ui.Center)
	}
	switch {
	case a.pixelThemeActive():
		a.pixelFrame(c, cap.Padding(5, 6), p.identity.nowPlaying, false)
	case a.y2kActive():
		cap.Padding(4, 6).Radius(2).Background(p.identity.raised)
	case a.carbonActive():
		cap.Padding(6, 8).Radius(10).Background(p.identity.raised)
	case a.materialTheme():
		cap.Padding(3, 7, 7, 7)
	}
	cap.Children(func() {
		if a.pixelThemeActive() {
			ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
				pixelCounter(c, ui.Text(c, fmt.Sprintf("%02d", index+1))).FontSize(11).TextColor(p.accent).AccessHidden(true)
				metadataText(c, name).FontWeight(670).FontSize(14).SingleLine().MinWidth(0).Grow(1)
			})
		} else {
			t := metadataText(c, name).FontWeight(690).FontSize(15).SingleLine().MinWidth(0)
			if a.settings.AppTheme == "signal" {
				p.identityHeading(c, t, 15, 730)
			}
			if centered {
				t.TextAlign(ui.Center)
			}
		}
		ui.Text(c, count).FontSize(12).TextColor(p.muted).SingleLine()
	})
}

func (a *app) localDialogSkin(c *ui.Context, e ui.Element) {
	p := a.pal
	s := a.localShape()
	switch {
	case a.materialTheme():
		a.materialDialogPanel(c, e)
	case p.liquidGlassSelected():
		a.liquidDialogSurface(e)
	case a.pixelThemeActive():
		a.pixelFrame(c, e, p.sidebar, true)
	case a.y2kActive():
		a.y2kPaneSurface(c, e)
	case a.chromeActive():
		e.Background(p.sidebar).Radius(s.edge)
		chromeTrim(e, s.edge, c.Preferences().HighContrast)
	case a.carbonActive():
		a.carbonSheet(c, e, p.sidebar, 22)
	case p.identity != nil:
		e.Radius(p.identity.panelRadius).Background(p.identity.raised)
	case a.settings.AppTheme == "blue-hour" || a.settings.AppTheme == "velvet-room":
		e.Radius(s.edge).Background(p.sidebar)
	}
	if c.Preferences().HighContrast {
		e.Border(1, p.text)
	}
}

func (a *app) localSearchSkin(c *ui.Context, e ui.Element) {
	p := a.pal
	if p.identity != nil {
		e.Radius(p.identity.controlRadius)
	}
	switch {
	case a.pixelThemeActive():
		e.Radius(1).Background(p.identity.nowPlaying)
	case a.y2kActive():
		e.Radius(2).Background(p.bg)
	case a.materialTheme():
		e.Radius(17).Background(a.materialTone(materialControl))
	case a.carbonActive():
		e.Radius(16).Background(p.identity.raised)
	case a.settings.AppTheme == "blue-hour":
		e.Radius(4)
	case a.settings.AppTheme == "velvet-room":
		e.Radius(15)
	}
	// Keep the platform's focus ring and text editing / IME intact.
}
