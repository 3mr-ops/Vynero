//go:build windows

package app

import (
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/l10n"
)

func TestTaskbarSettingsNavigation(t *testing.T) {
	for _, lang := range []string{"en", "ar"} {
		t.Run(lang, func(t *testing.T) {
			testLanguage(t, lang)
			for _, width := range []int{900, 1500} {
				a := newTestApp()
				a.settings = defaultSettings()
				a.settings.path = filepath.Join(t.TempDir(), "settings.json")
				a.settings.TaskbarTheme = "frost"
				a.settings.TaskbarLyricsFont = "graffiti"
				a.settings.LyricsArabicFont = "ruqaa"
				a.settings.TaskbarLyricsPresentation = "focus"
				before, _ := json.Marshal(a.settings)
				a.route = route{page: pageSettings}
				a.settingsSection = settingsTaskbar
				view := ui.NewTester(a.view, width, 1400)
				if lang == "ar" {
					view.SetDirection(ui.RightToLeft)
				}
				view.SetPreferences(ui.Preferences{ReduceMotion: true})
				check := func(want, absent []string) {
					t.Helper()
					view.Frame()
					for _, label := range want {
						if !view.HasText(l10n.T(label)) {
							t.Fatalf("%s width %d: missing %s", lang, width, label)
						}
					}
					for _, label := range absent {
						if view.HasText(l10n.T(label)) {
							t.Fatalf("%s width %d: unexpected %s", lang, width, label)
						}
					}
				}
				click := func(label string) {
					t.Helper()
					if err := view.Click(l10n.T(label)); err != nil {
						t.Fatal(err)
					}
					view.Frame()
					view.Advance(300 * time.Millisecond)
				}
				check([]string{"Player appearance", "Player placement", "Player behavior", "Taskbar lyrics", "Widget theme", "Color palette", "Widget layout", "Corner radius"}, []string{"Show taskbar lyrics", "Hide after pausing"})
				click("Player placement")
				check([]string{"Monitor", "Taskbar position", "Taskbar player width"}, []string{"Hide after pausing", "Widget theme", "Show taskbar lyrics"})
				click("Player behavior")
				check([]string{"Visibility", "Hide after pausing", "Show over fullscreen apps", "Volume"}, []string{"Taskbar position", "Show taskbar lyrics", "Widget theme"})
				click("Taskbar lyrics")
				if a.settingsSection != settingsTaskbarLyrics {
					t.Fatal("lyrics did not open independent sidebar page")
				}
				check([]string{"Lyrics preview", "Lyrics placement", "Lyrics style and animation", "Lyrics typography", "Show taskbar lyrics", "Arabic lyrics font", "Lyrics presentation"}, []string{"Player placement", "Player behavior", "Widget theme", "Hide after pausing"})
				// Search opens the appropriate page, rather than a mixed settings card.
				a.settingsQuery = l10n.T("Hide after pausing")
				view.Frame()
				click("Open")
				if a.settingsSection != settingsTaskbar || a.taskbarTab != taskbarTabBehavior {
					t.Fatal("behavior search did not route to behavior")
				}
				a.settingsQuery = l10n.T("Taskbar Arabic lyrics font")
				view.Frame()
				click("Open")
				if a.settingsSection != settingsTaskbarLyrics || a.settingsQuery != "" {
					t.Fatal("Arabic font search did not route to taskbar lyrics")
				}
				after, _ := json.Marshal(a.settings)
				if string(before) != string(after) {
					t.Fatal("navigation changed existing user settings")
				}
				if width == 1500 {
					saveTestFrame(t, view, "taskbar-lyrics-settings-"+lang+".png")
				}
			}
		})
	}
}

func TestTaskbarLyricsSizeSliderIndependent(t *testing.T) {
	testLanguage(t, "en")
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settings.LyricsTextSize = "large"
	if got := a.settings.taskbarLyricsScaleValue(); got != 128 {
		t.Fatalf("legacy large setting not preserved: %v", got)
	}
	a.settings.TaskbarLyricsScale = 100
	view := ui.NewTester(func(c *ui.Context) { a.taskbarLyricsSizeSlider(c, paletteFor(c.Theme())) }, 500, 140)
	view.Frame()
	slider, ok := view.AccessByRole(ui.RoleSlider, "Taskbar lyric text size")
	if !ok {
		t.Fatal("size slider missing")
	}
	r := slider.Bounds
	view.ClickAt(r.X+r.W*.22, r.Y+r.H*.5)
	view.Frame()
	if got := a.settings.TaskbarLyricsScale; got <= 60 || got >= 95 || a.settings.LyricsTextSize != "large" {
		t.Fatalf("slider did not update only taskbar: %v, %q", got, a.settings.LyricsTextSize)
	}
	var saved settings
	data, _ := json.Marshal(a.settings)
	if err := json.Unmarshal(data, &saved); err != nil || saved.taskbarLyricsScaleValue() != a.settings.taskbarLyricsScaleValue() {
		t.Fatalf("slider not persisted: %v / %v", err, saved.TaskbarLyricsScale)
	}
	if err := view.Click("Reset taskbar lyric text size"); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	if a.settings.TaskbarLyricsScale != 100 || a.settings.LyricsTextSize != "large" {
		t.Fatal("reset changed global size")
	}
	line := taskbarTimedFixture("Bright new morning")
	var m taskbarPhraseCache
	size := 60.0
	v := ui.NewTester(func(c *ui.Context) {
		m.setTaskbarScale(size)
		drawTaskbarCue(c, &m, line, 2*time.Second, 1, 420, 42, "", "", "", "still", taskbarLyricArtwork{}, false)
	}, 420, 42)
	v.Frame()
	small := m.size
	size = 125
	v.Frame()
	if m.size <= small+2 {
		t.Fatalf("rendered size did not change: %v -> %v", small, m.size)
	}
}
