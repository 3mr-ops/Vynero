package app

import (
	"bytes"
	"github.com/egoist/mygo/ui"
	"os"
	"path/filepath"
	"testing"
	"time"
	"vinyl/internal/l10n"
)

// Every customized theme keeps the stock structural identity. Roles must
// react independently, and contrast-safe selection ink must belong to the
// primary hue instead of leaking a prior theme's hardcoded color.
func TestThemeColorPrimarySecondaryRoleMapping(t *testing.T) {
	for _, id := range []string{"", "midnight", materialLightAppID, materialDarkAppID, liquidGlassThemeID, carbonThemeID, "signal", pixelAppThemeID} {
		t.Run(id, func(t *testing.T) {
			a := newTestApp()
			stock := a.themePalette(id, true)
			a.settings.ThemeColors = map[string]themeColorSet{id: {Primary: "#DD2727"}}
			primary := a.themePalette(id, true)
			if primary.bg != stock.bg || primary.sidebar != stock.sidebar || primary.accent == stock.accent {
				t.Fatal("primary touched secondary surface or didn't update accent")
			}
			if stock.identity != nil {
				if primary.identity.raised != stock.identity.raised || primary.identity.nowPlaying != stock.identity.nowPlaying || primary.identity.navRadius != stock.identity.navRadius || primary.identity.panelRadius != stock.identity.panelRadius || primary.identity.liquidGlass != stock.identity.liquidGlass {
					t.Fatal("primary changed other surface or style")
				}
			}
			if id == "midnight" {
				ink := primary.identity.onSelected
				if !(ink.R > ink.G && ink.R > ink.B && ink != stock.identity.onSelected) || paletteContrast(ink, primary.identity.selected) < 4.5 {
					t.Fatal("selected Midnight ink not derived from primary red", ink)
				}
			}
			a.settings.ThemeColors[id] = themeColorSet{Primary: "#DD2727", Secondary: "#CB56CA"}
			colored := a.themePalette(id, true)
			if colored.bg == primary.bg || colored.sidebar == primary.sidebar || colored.bg == colored.sidebar {
				t.Fatal("no secondary gradient/stepped tint", colored)
			}
			if colored.identity != nil {
				if colored.identity.raised == primary.identity.raised || colored.identity.nowPlaying == primary.identity.nowPlaying || colored.identity.panelRadius != primary.identity.panelRadius {
					t.Fatal("secondary failed to reach active identity panels")
				}
				if paletteContrast(colored.identity.selected, colored.identity.onSelected) < 4.5 || paletteContrast(white, colored.identity.nowPlaying) < 4.5 {
					t.Fatal("unreadable selected/playing surfaces")
				}
			}
			for _, bed := range []ui.Color{colored.bg, colored.sidebar, colored.press.Over(colored.sidebar)} {
				if paletteContrast(colored.text, bed) < 4.5 || paletteContrast(colored.accent, bed) < 4.5 {
					t.Fatal("unsafe text/accent", bed, colored.accent)
				}
			}
			// Extremely black/white/neon combinations must not make text disappear.
			for _, pair := range []themeColorSet{{Primary: "#000000", Secondary: "#FFFFFF"}, {Primary: "#FFFFFF", Secondary: "#000000"}, {Primary: "#FF0000", Secondary: "#00FF00"}, {Primary: "#00FFFF", Secondary: "#FF00FF"}} {
				a.settings.ThemeColors[id] = pair
				c := a.themePalette(id, true)
				for _, bed := range []ui.Color{c.bg, c.sidebar, c.press.Over(c.sidebar)} {
					if paletteContrast(c.text, bed) < 4.5 || paletteContrast(c.accent, bed) < 4.5 {
						t.Fatal("unreadable extreme customized pair", id, pair, bed, c.accent)
					}
				}
				if c.identity != nil && paletteContrast(c.identity.onSelected, c.identity.selected) < 4.5 {
					t.Fatal("selected contrast", id, pair)
				}
			}
			a.settings.ThemeColors[id] = themeColorSet{}
			if a.themePalette(id, true) != stock {
				t.Fatal("defaults changed after restore")
			}
		})
	}
}

// Drive the real native UI renderer through Appearance. Capture the user's
// Midnight red-on-mint regression, plus representative light/dark themes.
func TestLiveThemeAppearanceApplyCancelAndDisk(t *testing.T) {
	for _, id := range []string{"midnight", "", materialDarkAppID, liquidGlassThemeID, carbonThemeID} {
		for _, lang := range []string{"en", "ar"} {
			// Both languages get the full theme which had the reported failure;
			// representative other themes get the same real renderer in English.
			if id != "midnight" && lang == "ar" {
				continue
			}
			t.Run(id+"/"+lang, func(t *testing.T) {
				testLanguage(t, lang)
				a := newTestApp()
				a.settings = defaultSettings()
				a.settings.AppTheme = id
				a.settings.Language = lang
				a.settings.Appearance = "dark"
				a.settings.path = filepath.Join(t.TempDir(), "settings.json")
				if e := a.settings.save(); e != nil {
					t.Fatal(e)
				}
				a.route = route{page: pageSettings}
				a.settingsQuery = l10n.T("Theme colors")
				tt := ui.NewTesterWith(a.view, 1120, 830, ui.TesterOptions{Dark: true, Preferences: ui.Preferences{ReduceMotion: true}, Now: time.Unix(1_700_000_000, 0)})
				if lang == "ar" {
					tt.SetDirection(ui.RightToLeft)
				}
				tt.Frame()
				prefix := id
				if prefix == "" {
					prefix = "simple"
				}
				tap := func(label string) { t.Helper(); click(t, tt, l10n.T(label)); tt.Frame() }
				well := func(role string) {
					t.Helper()
					v, ok := tt.AccessByRole(ui.RoleColorWell, l10n.T(role))
					if !ok {
						t.Fatalf("missing color well %s", role)
					}
					tt.ClickAt(v.Bounds.X+v.Bounds.W/2, v.Bounds.Y+v.Bounds.H/2)
					tt.Frame()
				}
				read := func() []byte {
					t.Helper()
					b, e := os.ReadFile(a.settings.path)
					if e != nil {
						t.Fatal(e)
					}
					return b
				}
				tap("Edit")
				before := a.pal
				disk := read()
				saveTestFrame(t, tt, "live-colors-"+prefix+"-"+lang+"-before.png")
				primaryPreset, expected := "Red", "#FF715A"
				if id == carbonThemeID {
					primaryPreset, expected = "Gold", "#F8CE63"
				}
				well("Primary color")
				tap(primaryPreset)
				if a.settings.ThemeColors[id].Primary != "" || a.pal.accent == before.accent || a.pal.sidebar != before.sidebar || !bytes.Equal(disk, read()) {
					t.Fatal("live primary failed or wrote disk")
				}
				if id == "midnight" && !(a.pal.identity.onSelected.R > a.pal.identity.onSelected.G && a.pal.identity.onSelected.R > a.pal.identity.onSelected.B) {
					t.Fatal("Appearance ink stayed mint")
				}
				saveTestFrame(t, tt, "live-colors-"+prefix+"-"+lang+"-primary-live.png")
				tap("Apply")
				committed := a.pal
				saved := read()
				if a.settings.ThemeColors[id].Primary != expected || bytes.Equal(saved, disk) {
					t.Fatal("Apply did not persist")
				}
				saveTestFrame(t, tt, "live-colors-"+prefix+"-"+lang+"-primary-applied.png")
				if id == "midnight" {
					well("Primary color")
					tap("Custom color")
					var sq ui.AccessInfo
					ok := false
					for _, n := range tt.AccessAll() {
						if n.Role == ui.RoleSlider && n.Bounds.H > 70 && n.Focusable && !n.Offscreen {
							sq = n
							ok = true
							break
						}
					}
					if !ok {
						t.Fatal("custom saturation/brightness field missing")
					}
					v := sq.Bounds
					t.Logf("picker slider: %+v", sq)
					saveTestFrame(t, tt, "live-colors-"+prefix+"-"+lang+"-custom-before.png")
					tt.Press(v.X+v.W*.65, v.Y+v.H*.23)
					tt.Frame()
					one := a.pal.accent
					oneDraft := a.themeColorPicker.draft
					tt.Move(v.X+v.W*.30, v.Y+v.H*.35)
					tt.Frame()
					two := a.pal.accent
					if one == two || !bytes.Equal(saved, read()) {
						t.Fatalf("drag did not repaint or saved: palette %v to %v, draft %v to %v, disk same %v, open %v", one, two, oneDraft, a.themeColorPicker.draft, bytes.Equal(saved, read()), a.themeColorPicker.open)
					}
					saveTestFrame(t, tt, "live-colors-"+prefix+"-"+lang+"-custom-drag.png")
					tt.Release(v.X+v.W*.30, v.Y+v.H*.35)
					tt.Frame()
					tt.Key(0, ui.KeyEscape)
					tt.Frame()
					if a.pal != committed || !bytes.Equal(saved, read()) {
						t.Fatal("custom drag did not revert exactly")
					}
				}
				well("Secondary color")
				tap("Purple")
				if a.settings.ThemeColors[id].Secondary != "" || a.pal.sidebar == committed.sidebar || !bytes.Equal(saved, read()) {
					t.Fatal("secondary preview did not tint or wrote disk")
				}
				saveTestFrame(t, tt, "live-colors-"+prefix+"-"+lang+"-secondary-live.png")
				tap("Cancel")
				if a.pal != committed || !bytes.Equal(saved, read()) || a.themeColorPicker.open {
					t.Fatal("Cancel failed to restore exact applied palette")
				}
				well("Secondary color")
				tap("Blue")
				tap("Apply")
				after := a.pal
				if a.settings.ThemeColors[id].Secondary != "#5798FF" || after.sidebar == committed.sidebar {
					t.Fatal("secondary Apply did not persist")
				}
				saveTestFrame(t, tt, "live-colors-"+prefix+"-"+lang+"-both-applied.png")
				otherPreset := "Gold"
				if id == carbonThemeID {
					otherPreset = "Red"
				}
				well("Primary color")
				tap(otherPreset)
				tt.Key(0, ui.KeyEscape)
				tt.Frame()
				if a.pal != after || a.themeColorPicker.open {
					t.Fatal("Escape leaked the draft")
				}
				// Closing a route while a preview is active cannot leak an unsaved color.
				well("Primary color")
				tap(otherPreset)
				a.route = route{page: pageHome}
				a.settingsColorOpen = false
				tt.Frame()
				if a.themeColorPicker.open || a.pal != after {
					t.Fatal("draft leaked on route change")
				}
			})
		}
	}
}

func TestLiveThemeDoneCommitsDraft(t *testing.T) {
	testLanguage(t, "en")
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.AppTheme = "midnight"
	a.route = route{page: pageSettings}
	a.settingsQuery = "Theme colors"
	tt := ui.NewTesterWith(a.view, 1120, 830, ui.TesterOptions{Dark: true, Preferences: ui.Preferences{ReduceMotion: true}})
	tt.Frame()
	click(t, tt, "Edit")
	tt.Frame()
	well, ok := tt.AccessByRole(ui.RoleColorWell, "Primary color")
	if !ok {
		t.Fatal("missing well")
	}
	tt.ClickAt(well.Bounds.X+well.Bounds.W/2, well.Bounds.Y+well.Bounds.H/2)
	tt.Frame()
	click(t, tt, "Red")
	tt.Frame()
	click(t, tt, "Done")
	tt.Frame()
	if a.settings.ThemeColors["midnight"].Primary != "#FF715A" || a.settingsColorOpen {
		t.Fatal("Done didn't commit open draft", a.settings.ThemeColors["midnight"], a.settingsColorOpen)
	}
}
