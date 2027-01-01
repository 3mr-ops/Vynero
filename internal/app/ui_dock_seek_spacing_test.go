package app

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"testing"
	"time"
	"vinyl/internal/l10n"
)

func TestMainDockSeekBreathingRoom(t *testing.T) {
	for _, lang := range []string{"en", "ar"} {
		t.Run(lang, func(t *testing.T) {
			testLanguage(t, lang)
			for _, theme := range []struct{ id, name string }{{"", "simple"}, {pixelAppThemeID, "pixel"}, {carbonThemeID, "carbon"}, {chromeThemeID, "chrome"}, {y2kThemeID, "y2k"}} {
				for _, width := range []int{1440, 880} {
					t.Run(fmt.Sprintf("%s-%d", theme.name, width), func(t *testing.T) {
						a := playerBarTestApp(playerBarCase{name: "song"})
						a.settings.AppTheme = theme.id
						a.settings.Language = lang
						a.settings.GlassIntensity = 0
						a.settings.Smoke = false
						a.pl.Hold(0)
						const height = 820
						v := ui.NewTesterWith(a.view, width, height, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}, Now: time.Unix(700, 0)})
						if lang == "ar" {
							v.SetDirection(ui.RightToLeft)
						}
						v.Frame()
						if theme.id == pixelAppThemeID && !a.pixelThemeActive() {
							t.Fatal("not actual Pixel Deck route")
						}
						var controls []ui.Rect
						for _, label := range []string{"Previous", "Play/Pause", "Next", "Shuffle", "Repeat"} {
							b, ok := v.Find(l10n.T(label))
							if !ok || b.W <= 0 || b.H <= 0 {
								t.Fatalf("missing %s", label)
							}
							if b.Y < float32(height-playerBarHeight) || b.Y+b.H > height+.5 {
								t.Fatalf("%s outside dock: %+v", label, b)
							}
							controls = append(controls, b)
						}
						seek, ok := v.AccessByRole(ui.RoleSlider, l10n.T("Playback position"))
						if !ok || seek.Bounds.W < 40 || seek.Bounds.H < 14 || seek.Bounds.Y+seek.Bounds.H > height+.5 {
							t.Fatalf("seek clipped: %+v", seek.Bounds)
						}
						for _, b := range controls {
							if gap := seek.Bounds.Y - b.Y - b.H; gap < 4 {
								t.Fatalf("seek/transport gap %.2f DIP: %+v %+v", gap, b, seek.Bounds)
							}
						}
						b := seek.Bounds
						v.Press(b.X+b.W*.25, b.Y+b.H/2)
						v.Move(b.X+b.W*.75, b.Y+b.H/2)
						if a.pl.Position() != 0 {
							t.Fatalf("seek committed before release: %v", a.pl.Position())
						}
						v.Release(b.X+b.W*.75, b.Y+b.H/2)
						v.Frame()
						if pos := a.pl.Position(); pos < 149*time.Second || pos > 151*time.Second {
							t.Fatalf("LTR seek failed: %v", pos)
						}
						t.Logf("seek starts %.1f DIP below play target; rail %.1f×%.1f", b.Y-controls[1].Y-controls[1].H, b.W, b.H)
						if theme.id == pixelAppThemeID {
							saveTestFrame(t, v, fmt.Sprintf("pixel-dock-seek-gap-%s-%d.png", lang, width))
						}
					})
				}
			}
		})
	}
}
