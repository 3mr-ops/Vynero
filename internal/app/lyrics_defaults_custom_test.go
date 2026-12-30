package app

import (
	"encoding/json"
	"github.com/egoist/mygo/ui"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestNewLyricDefaultsAndInterfaceLanguages(t *testing.T) {
	s := defaultSettings()
	if s.LyricsStyle != "focused" || s.LyricsTheme != "cover" {
		t.Fatal("incorrect defaults")
	}
	for _, lang := range []string{"it", "ja", "zh-Hans", "zh-Hant"} {
		if supportedLanguage(lang) {
			t.Fatalf("retired interface language %s", lang)
		}
	}
	if !supportedLanguage("ar") || !supportedLanguage("en") {
		t.Fatal("English or Arabic unavailable")
	}
	if err := json.Unmarshal([]byte(`{"lyricsStyle":"classic","lyricsTheme":"cover"}`), &s); err != nil || s.LyricsStyle != "classic" || s.LyricsTheme != "cover" {
		t.Fatal("explicit existing selections not preserved")
	}
}

func TestCustomLyricsBackgroundSelection(t *testing.T) {
	testLanguage(t, "en")
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.open(route{page: pageSettings})
	a.settingsSection = settingsLyrics
	v := ui.NewTester(a.view, 1360, 1350)
	v.Frame()
	if !v.HasText("Focused lyrics") {
		t.Fatal("Focused not selected by default")
	}
	if err := v.Click("Cover art colors"); err != nil {
		t.Fatalf("open background: %v", err)
	}
	v.Advance(300 * time.Millisecond)
	v.Frame()
	for _, name := range []string{"Dark", "Theme colors", "Custom color"} {
		if !v.HasText(name) {
			t.Fatalf("missing background option %s", name)
		}
	}
	if err := v.Click("Custom color"); err != nil {
		t.Fatal(err)
	}
	v.Frame()
	v.Advance(350 * time.Millisecond)
	if a.settings.LyricsTheme != "custom" || !v.HasText("Lyrics background color") {
		t.Fatal("custom picker not shown")
	}
	if hue, ok := v.AccessByRole(ui.RoleSlider, "Hue"); ok {
		v.ClickAt(hue.Bounds.X+hue.Bounds.W*.3, hue.Bounds.Y+hue.Bounds.H*.5)
	} else {
		t.Fatalf("picker Hue slider missing: %v", v.Texts())
	}
	v.Frame()
	if a.settings.LyricsBackgroundColor == "" {
		t.Fatal("picker did not persist RGB")
	}
	b, err := os.ReadFile(a.settings.path)
	if err != nil {
		t.Fatal(err)
	}
	var saved settings
	if json.Unmarshal(b, &saved) != nil || saved.LyricsBackgroundColor != a.settings.LyricsBackgroundColor {
		t.Fatal("custom RGB not saved")
	}
	a.npPane = paneLyrics
	a.settings.LyricsBackgroundColor = "#EFEEEE"
	c, ok := a.customLyricsBed(false)
	if !ok || paletteContrast(c, white) < 4.5 {
		t.Fatal("light color is unreadable")
	}
	a.settings.LyricsBackgroundColor = "#184528"
	c, ok = a.customLyricsBed(false)
	if !ok || c != ui.Hex("#184528") {
		t.Fatal("safe requested color changed")
	}
	a.settings.LyricsTheme = ""
	if _, ok = a.customLyricsBed(false); ok {
		t.Fatal("custom color leaked into default backdrop")
	}
}

func TestCustomLyricsBackgroundKeepsFog(t *testing.T) {
	a, view, _ := playingApp()
	a.nowPlaying = true
	a.settings.AppTheme = "velvet-room"
	a.settings.LyricsVisualizer = "album"
	a.settings.Fog = true
	a.settings.LyricsTheme = "custom"
	a.settings.LyricsBackgroundColor = "#184528"
	for _, pane := range []int{paneLyrics, paneStage} {
		a.npPane = pane
		view.Frame()
		view.Advance(npSettle)
		if c := a.backdropCache; !c.fog || c.canvas == nil || c.tint != ui.Hex("#184528") || c.art != nil {
			t.Fatalf("custom background failed to preserve tinted fog in pane %d", pane)
		}
	}
	a.settings.LyricsTheme = "auto"
	view.Frame()
	view.Advance(npSettle)
	if c := a.backdropCache; !c.fog || c.art != nil || c.tint == ui.Hex("#184528") {
		t.Fatal("theme colors did not restore theme-tinted fog")
	}
}
