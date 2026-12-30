package app

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/l10n"
)

func TestAboutDeveloperCreditAndUpdateChannel(t *testing.T) {
	oldPreview, oldCandidate, oldOpen := PrivatePreview, LocalCandidate, openAboutLink
	t.Cleanup(func() { PrivatePreview, LocalCandidate, openAboutLink = oldPreview, oldCandidate, oldOpen })
	LocalCandidate = ""
	for _, locale := range []string{"en", "ar"} {
		for _, preview := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/preview=%t", locale, preview), func(t *testing.T) {
				testLanguage(t, locale)
				PrivatePreview = preview
				a, _ := updateApp(nil, nil)
				a.settings.Language = locale
				a.settings.AppTheme = "velvet-room"
				a.upd.enabled = !preview
				if !preview {
					a.upd.installPortable = func(context.Context, *release, func(int64, int64)) error { return nil }
				}
				a.openUpdateSettings()
				w := 1300
				if locale == "ar" {
					w = 760
				}
				tt := ui.NewTester(a.view, w, 1080)
				if locale == "ar" {
					tt.SetDirection(ui.RightToLeft)
				}
				tt.SetPreferences(ui.Preferences{ReduceMotion: true})
				tt.Frame()
				for _, label := range []string{"Mero (3mr-ops)", l10n.T("License & notices"), l10n.T("Project links"), "AGPL-3.0"} {
					if !tt.HasText(label) {
						t.Fatalf("missing %q: %v", label, tt.Texts())
					}
				}
				if preview {
					if !tt.HasText(l10n.T("Preview build")) || !tt.HasText(l10n.T("Test build")) ||
						tt.HasText(l10n.T("In-place updates enabled")) {
						t.Fatal("misleading preview status")
					}
				} else if !tt.HasText(l10n.T("Stable release")) || !tt.HasText(l10n.T("In-place updates enabled")) {
					t.Fatal("signed update capability missing")
				}
				saveTestFrame(t, tt, fmt.Sprintf("about-redesign-%s-%t.png", locale, preview))
				var opened string
				openAboutLink = func(address string) error { opened = address; return nil }
				if r, ok := tt.Find(l10n.T("Open website")); ok && r.Y+r.H > 980 {
					tt.Scroll(250, 760, 0, 560)
					tt.Advance(300 * time.Millisecond)
					tt.Frame()
				}
				if err := tt.Click(l10n.T("Open website")); err != nil {
					t.Fatalf("website button: %v", err)
				}
				if opened != "https://3mr-ops.github.io/Vynero/" {
					t.Fatalf("unexpected link %q", opened)
				}
			})
		}
	}
}
