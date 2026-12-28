package app

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/l10n"
)

// Waiting for lyrics cannot hide/reopen a reader. Only a completed miss
// centers the existing visualizer; the actual optional queue pushes it
// inline-start and a second press restores the centered position.
func TestNoLyricsReaderCentersAndRetainsPendingGeometry(t *testing.T) {
	for _, lang := range []string{"en", "ar"} {
		for _, tc := range []struct{ name, theme, mode, cover string }{
			{"standard", "", "album", "Album cover"},
			{"jewel", "", jewelCaseMode, "CD case"},
			{"signal", "signal", "album", "Album cover"},
			{"nothing", carbonThemeID, "album", "Album cover"},
			{"deep-glass", "", "deep-glass", "Album cover"},
		} {
			t.Run(lang+"/"+tc.name, func(t *testing.T) {
				testLanguage(t, lang)
				a := portraitTestApp(lang == "ar")
				a.settings.Language = lang
				a.settings.AppTheme = tc.theme
				a.settings.LyricsVisualizer = tc.mode
				a.settings.LyricsTheme = "dark"
				a.settings.OnboardingTourCompleted = true
				a.settings.GlassIntensity = 0
				a.settings.Fog = false
				a.npPane = paneLyrics
				lines, _ := a.pl.Lyrics()
				a.pl.SetLyricsPending()
				w, h := 1400, 800
				v := ui.NewTesterWith(a.view, w, h, ui.TesterOptions{Dark: true, Preferences: ui.Preferences{ReduceTransparency: true, HighContrast: true}, Now: time.Unix(1_700_000_000, 0), RefreshHz: 60})
				if lang == "ar" {
					v.SetDirection(ui.RightToLeft)
				}
				settle(v)
				center := func() float32 {
					r, ok := v.Find(l10n.T(tc.cover))
					if !ok {
						t.Fatalf("missing artwork: %v", v.Texts())
					}
					return r.X + r.W*.5
				}
				waiting := center()
				if math.Abs(float64(waiting-float32(w)*.5)) < 45 {
					t.Fatal("pending first fetch prematurely centered cover")
				}
				a.pl.SetLyrics(nil)
				v.Frame()
				v.Advance(80 * time.Millisecond)
				closing := center()
				target := float32(w) * .5
				if (waiting-target)*(closing-target) < 0 || math.Abs(float64(closing-target)) >= math.Abs(float64(waiting-target)) {
					t.Fatalf("cover crossed the center before the reader closed: %.1f → %.1f", waiting, closing)
				}
				settle(v)
				centered := center()
				if math.Abs(float64(centered-float32(w)*.5)) > 18 {
					t.Fatalf("expected centered artwork: %.1f", centered)
				}
				if v.HasText(l10n.T("Lyrics unavailable")) {
					t.Fatal("empty reader visible")
				}
				a.pl.SetLyricsPending()
				settle(v)
				if p := center(); math.Abs(float64(p-centered)) > 2 {
					t.Fatalf("pending track switch moved artwork: %.1f to %.1f", centered, p)
				}
				click(t, v, l10n.T("List"))
				v.Advance(100 * time.Millisecond)
				mid := center()
				v.Advance(500 * time.Millisecond)
				v.Frame()
				opened := center()
				d := float32(1)
				if lang == "ar" {
					d = -1
				}
				if (centered-opened)*d < 45 || (mid-opened)*d < 1 || (centered-mid)*d < 1 {
					t.Fatalf("not animated in intended direction: %.1f %.1f %.1f", centered, mid, opened)
				}
				if a.npPane != paneQueue || len(a.pl.Queue()) != 1 {
					t.Fatal("toggle changed actual queue")
				}
				click(t, v, l10n.T("Show lyrics"))
				settle(v)
				if p := center(); math.Abs(float64(p-centered)) > 2 {
					t.Fatalf("closed queue failed to return center: %.1f", p)
				}
				a.pl.SetLyrics(lines)
				settle(v)
				if p := center(); math.Abs(float64(p-waiting)) > 3 {
					t.Fatalf("real lyrics did not restore reader: %.1f != %.1f", p, waiting)
				}
			})
		}
	}
}
