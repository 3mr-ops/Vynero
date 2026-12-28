//go:build windows

package app

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/l10n"
)

// Click the actual taskbar-specific entry. The renderer and shared picker
// are additionally exercised on the headless target.
func TestExplicitArabicTaskbarEntry(t *testing.T) {
	testLanguage(t, "en")
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settings.TaskbarLyricsFont = "graffiti"
	view := ui.NewTester(func(c *ui.Context) { a.taskbarLyricsOptions(c, paletteFor(c.Theme())) }, 1150, 1150)
	view.Frame()
	if !view.HasText("Arabic lyrics font") {
		t.Fatal("missing entry")
	}
	if err := view.Click(l10n.T("Arabic lyrics font")); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	if err := view.Click(l10n.T("Ruqaa · رقعة")); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	if !view.HasText(arabicLyricSpecimen) || a.settings.LyricsArabicFont != "ruqaa" || a.settings.TaskbarLyricsFont != "graffiti" {
		t.Fatal("independent selection failed")
	}
}
