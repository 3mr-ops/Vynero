package app

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/ui"
)

type themeColorSet struct {
	Primary   string `json:"primary,omitempty"`
	Secondary string `json:"secondary,omitempty"`
}
type paletteMemo struct {
	dark    bool
	edit    themeColorSet
	palette palette
}

var colorLinear = func() [256]float64 {
	var out [256]float64
	for i := range out {
		x := float64(i) / 255
		if x <= .04045 {
			out[i] = x / 12.92
		} else {
			out[i] = math.Pow((x+.055)/1.055, 2.4)
		}
	}
	return out
}()

func paletteContrast(a, b ui.Color) float64 {
	luminance := func(c ui.Color) float64 {
		return .2126*colorLinear[c.R] + .7152*colorLinear[c.G] + .0722*colorLinear[c.B]
	}
	x, y := luminance(a), luminance(b)
	return (max(x, y) + .05) / (min(x, y) + .05)
}
func paletteInk(requested, safe ui.Color, ratio float64, surfaces ...ui.Color) ui.Color {
	for i := 0; i <= 16; i++ {
		v := requested.Mix(safe, float32(i)/16)
		ok := true
		for _, s := range surfaces {
			if paletteContrast(v, s) < ratio {
				ok = false
				break
			}
		}
		if ok {
			return v
		}
	}
	return safe
}
func paletteSurface(base, tint, ink ui.Color, amount float32) ui.Color {
	for i := 16; i >= 1; i-- {
		v := base.Mix(tint, amount*float32(i)/16)
		if paletteContrast(v, ink) >= 6 {
			return v
		}
	}
	return base
}
func paletteReadableOn(surface ui.Color) ui.Color {
	light, dark := ui.RGB(255, 255, 255), ui.RGB(0, 0, 0)
	if paletteContrast(light, surface) > paletteContrast(dark, surface) {
		return light
	}
	return dark
}
func paletteHex(c ui.Color) string { return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B) }

// The editor transaction stays entirely in view state; settings (including the
// distinction between a missing legacy entry and an explicit reset) stay exact
// until Apply/Done. Convert a new RGB value once, not every rendered frame.
func (s *themeColorPickerState) active() bool { return s.open || s.pendingDone }
func sameThemeRGB(a, b ui.Color) bool         { return a.R == b.R && a.G == b.G && a.B == b.B }
func (a *app) effectiveThemeColors(id string) (themeColorSet, bool) {
	edit, exists := a.settings.ThemeColors[id]
	s := &a.themeColorPicker
	if !s.active() || s.theme != id || sameThemeRGB(s.draft, s.original) {
		return edit, exists
	}
	if !sameThemeRGB(s.draft, s.hexColor) || s.hex == "" {
		s.hexColor = s.draft
		s.hex = paletteHex(s.draft)
	}
	edit = s.base
	if s.role == "primary" {
		edit.Primary = s.hex
	} else {
		edit.Secondary = s.hex
	}
	return edit, true
}
func (a *app) cancelThemeColorPreview() {
	s := a.themeColorPicker
	a.themeColorPicker = themeColorPickerState{snap: s.snap || s.active() && !sameThemeRGB(s.draft, s.original)}
}

// Do not animate an old selection fill against freshly changed ink. Only the
// palette-change frame snaps motion, keeping the rest of the theme's animations.
func (a *app) settleThemeColorMotion(c *ui.Context, before, after palette) {
	s := &a.themeColorPicker
	if s.active() || s.snap {
		oldSel, newSel := before.press, after.press
		if before.identity != nil {
			oldSel = before.identity.selected
		}
		if after.identity != nil {
			newSel = after.identity.selected
		}
		if before.bg != after.bg || before.sidebar != after.sidebar || before.accent != after.accent || oldSel != newSel {
			c.DisableAnimations()
		}
	}
	s.snap = false
}
func (a *app) commitThemeColorPreview() bool {
	s := a.themeColorPicker
	if !s.active() {
		return false
	}
	edit, _ := a.effectiveThemeColors(s.theme)
	dirty := !sameThemeRGB(s.draft, s.original)
	a.cancelThemeColorPreview()
	if !dirty {
		return false
	}
	a.setThemeColorSet(s.theme, edit)
	return true
}

// Tonalize a requested secondary into the existing appearance tone before
// blending it into the graded surfaces. It stays visibly the selected hue
// rather than being diluted into the original hue to pass contrast.
func paletteTonalSurface(base, tint, ink ui.Color, amount float32) ui.Color {
	tone := paletteInk(tint, paletteReadableOn(ink), 7, ink)
	return paletteSurface(base, tone, ink, amount)
}

func (a *app) themePalette(id string, dark bool) palette {
	t := selectedAppTheme(id)
	var p palette
	if t != nil {
		dark = t.dark
	}
	edit, exists := a.effectiveThemeColors(id)
	picker := &a.themeColorPicker
	preview := picker.active() && picker.theme == id && !sameThemeRGB(picker.draft, picker.original)
	if preview && picker.memoValid && picker.memo.dark == dark && picker.memo.edit == edit {
		return picker.memo.palette
	}
	if exists && !preview {
		if cached, ok := a.themeColorMemo[id]; ok && cached.dark == dark && cached.edit == edit {
			return cached.palette
		}
	}
	if t != nil {
		p = t.colors()
	} else if dark {
		p = paletteFor(ui.DarkTheme())
	} else {
		p = paletteFor(ui.LightTheme())
	}
	if !exists || edit == (themeColorSet{}) {
		return p
	}
	p = themePaletteWithColors(id, p, edit)
	if preview {
		picker.memo = paletteMemo{dark, edit, p}
		picker.memoValid = true
		return p
	}
	if a.themeColorMemo == nil {
		a.themeColorMemo = make(map[string]paletteMemo)
	}
	a.themeColorMemo[id] = paletteMemo{dark, edit, p}
	return p
}
func themePaletteWithColors(id string, p palette, edit themeColorSet) palette {
	primary, prime := customThemeColor(edit.Primary)
	secondary, second := customThemeColor(edit.Secondary)
	if !prime && !second {
		return p
	}
	p.customPrimary, p.customSecondary = prime, second
	stockAccent := p.accent
	if second {
		// Deliberately keep stepped darkness/lightness across roles. A secondary
		// never replaces every background with one flat swatch.
		p.bg = paletteTonalSurface(p.bg, secondary, p.text, .60)
		p.sidebar = paletteTonalSurface(p.sidebar, secondary, p.text, .79)
	}
	raised := p.sidebar
	if p.identity != nil {
		m := *p.identity
		if second {
			m.raised = paletteTonalSurface(m.raised, secondary, p.text, .72)
			m.nowPlaying = paletteTonalSurface(m.nowPlaying, secondary, white, .75)
			m.outline = m.raised.Mix(p.text, .27)
			p.hairline = m.outline
		}
		p.identity = &m
		raised = m.raised
	} else if second {
		p.hairline = p.sidebar.Mix(p.text, .20)
	}
	if !prime {
		primary = stockAccent
	}
	if prime {
		p.press = primary.Alpha(.14)
	}
	p.accent = paletteInk(primary, p.text, 4.5, p.bg, p.sidebar, raised, p.press.Over(p.sidebar), p.press.Over(raised))
	p.onAccent = paletteReadableOn(p.accent)
	p.muted = paletteInk(p.bg.Mix(p.text, .70), p.text, 4.5, p.bg, p.sidebar, raised)
	p.faint = paletteInk(p.bg.Mix(p.text, .48), p.text, 3, p.bg, p.sidebar, raised)
	if m := p.identity; m != nil {
		m.variant = p.muted
		switch id {
		case "signal", pixelAppThemeID, liquidGlassThemeID:
			// The stock theme uses a full accent plate; keep its bold contrast.
			m.selected = p.accent
			m.onSelected = paletteReadableOn(m.selected)
		case carbonThemeID, chromeThemeID:
			// Ivory and metal stay light, but pick up the primary's hue rather
			// than leaving a stale selection ink from an unrelated palette.
			if prime {
				m.selected = m.selected.Mix(paletteInk(primary, white, 5.5, ui.RGB(0, 0, 0)), .22)
			}
			surfaces := []ui.Color{m.selected}
			if id == chromeThemeID {
				surfaces = append(surfaces, ui.Hex("#A4A4A4"))
			}
			if prime {
				m.onSelected = paletteInk(primary, paletteReadableOn(m.selected), 4.5, surfaces...)
			}
		default:
			m.selected = paletteTonalSurface(m.raised, p.accent, p.text, .55)
			// Derive readable selected ink from the same requested primary. The
			// old Midnight mint was already contrast-safe on a red selection,
			// so reusing its template ink could never fix that mismatch.
			m.onSelected = paletteInk(primary, p.text, 4.5, m.selected)
		}
	}
	return p
}
func (a *app) themeColorsActive() bool {
	v, _ := a.effectiveThemeColors(a.settings.AppTheme)
	return v.Primary != "" || v.Secondary != ""
}
func (a *app) setThemeColorSet(id string, edit themeColorSet) {
	if a.themeColorPicker.theme == id {
		a.cancelThemeColorPreview()
	}
	if a.settings.ThemeColors == nil {
		a.settings.ThemeColors = make(map[string]themeColorSet)
	}
	// An empty entry records a reset to factory colors rather than inheriting the older global tint again.
	a.settings.ThemeColors[id] = edit
	a.changed()
}
