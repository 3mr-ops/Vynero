package app

import (
	"github.com/egoist/mygo/ui"
	"testing"
	"time"
	"vinyl/internal/l10n"
)

// The indicator follows actual queue state rather than treating an installed
// model or enabled preference as a live mixer. Both player surfaces must
// expose the same state and must disappear on returning to streaming.
func TestLocalAdaptiveIndicator(t *testing.T) {
	testLanguage(t, "en")
	previous := crossfadeHere
	crossfadeHere = true
	defer func() { crossfadeHere = previous }()
	a := newTestApp()
	q := &a.localFiles
	q.active, q.gen, q.current, q.mixEnabled, q.playing = true, 1, 0, true, true
	q.songs = []localSong{{id: 1}, {id: 2}}
	a.modelPacks.known, a.modelPacks.mixReady = true, true
	view := ui.NewTester(func(c *ui.Context) {
		p := paletteFor(c.Theme())
		c.Root().Column().Padding(10)
		a.localAdaptiveStatusView(c.Key("dock"), p.muted, p.accent, true)
		a.localAdaptiveStatusView(c.Key("header"), p.muted, p.accent, false)
	}, 450, 170)
	check := func(want string) {
		t.Helper()
		view.Frame()
		got, ok := a.localAdaptiveStatus()
		if !ok || got.short != want {
			t.Fatalf("expected %q, got %+v", want, got)
		}
		if !view.HasText(want) {
			t.Fatalf("rendered state missing for %s", want)
		}
	}
	check("Waiting")
	q.planning = true
	check("Preparing")
	q.planning = false
	q.clipID = 3
	check("Preparing")
	q.mixPrepared = true
	check("Ready")
	q.mixing = true
	check("Mixing")
	q.playing = false
	check("Paused")
	q.playing = true
	q.mixing = false
	q.clipID = 0
	q.mixPrepared = false
	q.mixStatus = "No reliable shared beat grid; keeping original tracks."
	check("Original playback")
	q.current = 1
	check("No next track")
	q.current = 0
	q.karaoke.enabled = true
	check("Karaoke")
	q.karaoke.enabled = false
	q.mixEnabled = false
	check("Off")
	q.active = false
	view.Frame()
	if _, ok := a.localAdaptiveStatus(); ok || view.HasText("Off") {
		t.Fatal("local status remained on streaming")
	}
}

// Real player routes must show one status, never two under the fullscreen
// overlay. Narrower themes use the same status, even on carousel/CD views.
func TestLocalAdaptiveStatusEveryVisualizer(t *testing.T) {
	for _, lang := range []string{"en", "ar"} {
		t.Run(lang, func(t *testing.T) {
			testLanguage(t, lang)
			prev := crossfadeHere
			crossfadeHere = true
			defer func() { crossfadeHere = prev }()
			a, _ := karaokeAppFixture(t)
			defer a.localFiles.close()
			a.localFiles.mixEnabled = true
			label := l10n.T("Adaptive Transition") + " · " + l10n.T("No next track")
			count := func(v *ui.Tester) int {
				n := 0
				for _, e := range v.AccessAll() {
					if e.Role == ui.RoleStatus && e.Name == label && !e.Offscreen {
						n++
					}
				}
				return n
			}
			v := ui.NewTester(a.view, 1320, 840)
			v.SetPreferences(ui.Preferences{ReduceMotion: true})
			if lang == "ar" {
				v.SetDirection(ui.RightToLeft)
			}
			v.Frame()
			if !v.HasText(l10n.T("Adaptive") + " · " + l10n.T("No next track")) {
				t.Fatalf("dock indicator absent: %q", v.Texts())
			}
			saveTestFrame(t, v, "Adaptive-dock-"+lang+".png")
			a.nowPlaying = true
			for _, mode := range append(append([]string{}, visualizerModes[:]...), prismMode) {
				a.settings.LyricsVisualizer = mode
				a.npPane = paneLyrics
				v.Frame()
				v.Advance(300 * time.Millisecond)
				v.Frame()
				if n := count(v); n != 1 {
					t.Errorf("%s indicator count %d", mode, n)
				}
			}
		})
	}
}
