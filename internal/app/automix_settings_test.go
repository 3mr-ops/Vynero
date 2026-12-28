package app

import (
	"errors"
	"github.com/egoist/mygo/ui"
	"testing"
	"vinyl/internal/player"
)

// Selecting an ending on the actual Playback page persists its ID and the
// audition button calls the isolated renderer rather than playing a track.
func TestAutoMixPlaybackSettings(t *testing.T) {
	testLanguage(t, "en")
	was := crossfadeHere
	crossfadeHere = true
	defer func() { crossfadeHere = was }()
	a := newTestApp()
	a.settings = defaultSettings()
	called := 0
	a.pl.NewWeb = func() (*player.Web, error) { called++; return nil, errors.New("no renderer") }
	a.open(route{page: pageSettings})
	a.settingsSection = settingsAudio
	v := ui.NewTester(a.view, 1450, 1350)
	v.Frame()
	click(t, v, "Choose ending")
	if _, ok := v.Find("Tape Stop"); !ok {
		t.Fatal("opening ending selector did not show tape stop")
	}
	saveTestFrame(t, v, "AutoMix-Playback-choices.png")
	click(t, v, "Tape Stop")
	if a.settings.AutoMix != "tape" {
		t.Fatalf("chosen ending: %q", a.settings.AutoMix)
	}
	node, ok := v.AccessByRole(ui.RoleSlider, "Effect starts")
	if !ok {
		t.Fatal("no timing control")
	}
	r := node.Bounds
	v.ClickAt(r.X+r.W*.85, r.Y+r.H/2)
	v.Frame()
	if a.settings.AutoMixLead < 7 {
		t.Fatalf("slider did not change ending lead: %.1f", a.settings.AutoMixLead)
	}
	saveTestFrame(t, v, "AutoMix-adjustable-lead.png")
	click(t, v, "Play test sound")
	if called != 1 || a.autoMixNotice == "" {
		t.Fatalf("preview request was lost: %d / %q", called, a.autoMixNotice)
	}
}
