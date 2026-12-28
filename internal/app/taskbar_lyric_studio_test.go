package app

import (
	"github.com/egoist/mygo/ui"
	"path/filepath"
	"testing"
	"vinyl/internal/l10n"
)

// Opening a single section should reveal its visual choices without mixing
// control groups; selections update the same prefs and preview the strip reads.
func TestTaskbarStudioInteraction(t *testing.T) {
	for _, tc := range []struct {
		lang, theme string
		w           int
	}{{"en", "midnight", 860}, {"ar", "material-light", 590}} {
		t.Run(tc.lang, func(t *testing.T) {
			testLanguage(t, tc.lang)
			a := newTestApp()
			a.settings = defaultSettings()
			a.settings.AppTheme = tc.theme
			a.settings.path = filepath.Join(t.TempDir(), "settings.json")
			v := ui.NewTester(func(c *ui.Context) {
				theme := *c.Theme()
				p := selectedAppTheme(tc.theme).apply(&theme)
				c.SetTheme(&theme)
				a.pal = p
				c.Root().Column().Padding(15).Gap(8).Background(p.bg)
				ui.Text(c, l10n.T("Taskbar lyrics")).FontSize(23).FontWeight(700).TextColor(p.text)
				a.taskbarLyricStudio(c, p, nil, func(sc *ui.Context, p palette) { ui.Text(sc, "monitor fixture") })
			}, tc.w, 980)
			if tc.lang == "ar" {
				v.SetDirection(ui.RightToLeft)
			}
			v.Frame()
			click := func(label string) {
				t.Helper()
				if err := v.Click(l10n.T(label)); err != nil {
					t.Fatalf("%s: %v; %q", label, err, v.Texts())
				}
				v.Frame()
			}
			if v.HasText(l10n.T("Nothing dots")) || v.HasText(l10n.T("Caveat Handwriting")) {
				t.Fatal("unopened controls exposed")
			}
			click("Line lift")
			if a.settings.TaskbarLyricsMotion != "lift" || a.taskbarLyricsPreview.IsZero() {
				t.Fatal("motion did not start its preview")
			}
			saveTestFrame(t, v, "Taskbar-lyrics-"+tc.theme+"-"+tc.lang+".png")
			click("Lyrics presentation")
			click("Word focus")
			if a.settings.TaskbarLyricsPresentation != "focus" || v.HasText(l10n.T("Side glide")) {
				t.Fatal("sections not independent")
			}
			click("Lyrics background")
			click("Frost")
			click("Lyrics font")
			click("Sedgwick Graffiti")
			click("Lyrics font")
			click("Arabic lyrics font")
			click("Ruqaa · رقعة")
			if a.settings.TaskbarLyricsFont != "graffiti" || a.settings.LyricsArabicFont != "ruqaa" || a.settings.TaskbarLyricsBackground != "frost" || a.taskbarStudioLine.Text != arabicLyricSpecimen {
				t.Fatal("typeface or preview reverted")
			}
			click("Lyrics placement")
			if !v.HasText("monitor fixture") {
				t.Fatal("monitor controls not mounted")
			}
		})
	}
}

// Legacy selections migrate independently of all other appearance settings.
func TestRetiredTaskbarStudioPicks(t *testing.T) {
	for _, m := range []string{"sweep", "still", "lift", "glide", "pulse", ""} {
		s := settings{TaskbarLyricsMotion: m, TaskbarLyricsPresentation: "signal", TaskbarLyricsFont: "graffiti"}
		s.restoreTaskbarStudioChoices()
		want := m
		if m == "sweep" || m == "still" {
			want = ""
		}
		if s.TaskbarLyricsMotion != want || s.TaskbarLyricsPresentation != "" || s.TaskbarLyricsFont != "graffiti" {
			t.Fatalf("incorrect saved option migration for %q", m)
		}
	}
}
