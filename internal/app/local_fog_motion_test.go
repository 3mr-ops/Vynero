package app

import (
	"bytes"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/player"
	"vinyl/internal/spotify"
)

// Native acceleration is simulated, but the selected local transport event,
// shared Now Playing backdrop, animation clock, shader, and pixels are real.
func TestLocalFogFollowsActiveDeck(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.Fog, a.settings.FogSpeed = true, 1
	a.pl.Cue([]spotify.Track{{ID: "retained-session", Duration: 180000}})
	q := &a.localFiles
	q.initialize(.5)
	q.active, q.current, q.gen = true, 0, 7
	q.songs = []localSong{{id: 1, name: "Synthetic local fixture", duration: 30}}
	event := func(playing bool) {
		a.localDeckEvent(player.LocalDeckEvent{Kind: "state", Gen: 7, ID: 1, Position: 2, Duration: 30, Playing: playing})
	}
	event(true)
	if a.pl.Playing() || !a.playbackPlayer().Playing() {
		t.Fatal("local and provider transport not isolated")
	}
	gpu := true
	view := ui.NewTesterWith(func(c *ui.Context) {
		a.backdropOnRenderer(c, nil, ui.Hex("#795381"), func(*ui.Painter) bool { return gpu })
	}, 78, 48, ui.TesterOptions{Dark: true, RefreshHz: 90, Now: time.Unix(700, 0)})
	advance := func(n int) {
		for range n {
			view.Advance(time.Second / 90)
		}
	}
	moved := func(label string) {
		t.Helper()
		d, pixels, canvas := a.backdropCache.drift, bytes.Clone(view.Image().Pix), a.backdropCache.canvas
		advance(60)
		if a.backdropCache.drift <= d || bytes.Equal(pixels, view.Image().Pix) || a.backdropCache.canvas != canvas || !view.FramePending() {
			t.Fatalf("%s: fog stationary or cache replaced: drift %v -> %v", label, d, a.backdropCache.drift)
		}
	}
	still := func(label string) {
		t.Helper()
		d := a.backdropCache.drift
		advance(30)
		if a.backdropCache.drift != d || view.FramePending() {
			t.Fatalf("%s: fog did not rest", label)
		}
	}
	moved("local playing with provider paused")
	event(false)
	view.Frame()
	for range 40 {
		view.Advance(100 * time.Millisecond)
	}
	still("paused")
	event(true)
	view.Frame()
	moved("local resume")
	view.SetPreferences(ui.Preferences{ReduceMotion: true})
	still("reduced motion")
	view.SetPreferences(ui.Preferences{})
	moved("restored")
	gpu = false
	view.Frame()
	still("software fallback")
	gpu = true
	q.pauseForProvider()
	view.Frame()
	still("provider paused")
	a.pl.Hold(time.Second)
	view.Frame()
	moved("provider resumes after local playback")
	if a.spectrum != nil {
		t.Fatal("standalone fog requested audio capture")
	}
}
