package app

import (
	"context"
	"testing"
	"vinyl/internal/lyrics"
	"vinyl/internal/player"
	"vinyl/internal/spotify"
)

func TestTranslationDemandNeedsARealLyricsSurface(t *testing.T) {
	for _, tc := range []struct {
		surfaces            lyricSurfaceDemand
		enabled, song, want bool
	}{
		{lyricSurfaceDemand{}, true, true, false},
		{lyricSurfaceDemand{main: true}, true, true, true},
		{lyricSurfaceDemand{desktop: true}, true, true, true},
		{lyricSurfaceDemand{mini: true}, true, true, true},
		{lyricSurfaceDemand{main: true, desktop: true}, true, true, true},
		{lyricSurfaceDemand{main: true}, false, true, false},
		{lyricSurfaceDemand{desktop: true}, true, false, false},
	} {
		if got := tc.surfaces.wantsTranslation(tc.enabled, tc.song); got != tc.want {
			t.Errorf("%+v => %t, want %t", tc, got, tc.want)
		}
	}
}

// The desktop overlay is the visible consumer even when the main window
// is absent. Closing that last surface cancels its existing owned cycle.
func TestTranslationLeavesDesktopCycleRunningUntilLastSurfaceCloses(t *testing.T) {
	if !bundledTranslationSupported {
		t.Skip("no bundled runtime on this platform")
	}
	a := translationLifecycleFixture()
	a.desk = &desk{a: a, shown: true}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a.translationLifecycle = &bundledTranslationLifecycle{cycle: &translationCycle{cancel: cancel}}
	a.win = nil
	a.syncTranslationDemand()
	if ctx.Err() != nil {
		t.Fatal("hidden main window canceled the visible desktop lyric consumer")
	}
	a.desk.shown = false
	a.syncTranslationDemand()
	if ctx.Err() != context.Canceled {
		t.Fatal("the last lyrics surface closed but its owned cycle kept running")
	}
}

func translationLifecycleFixture() *app {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.LyricsLanguage, a.settings.LyricsEndpoint = "ar", player.BundledTranslationURL
	// Set options before cueing the synthetic track, avoiding any lookup.
	a.pl.SetLyricsOptions(a.settings.lyricsOptions())
	a.pl.Cue([]spotify.Track{{ID: "offline-fixture"}})
	a.pl.SetLyrics([]lyrics.Line{{Text: "Synthetic original."}})
	return a
}

func TestTranslationIdleReleasesWorkerAndRestartsForUncachedLyrics(t *testing.T) {
	if !bundledTranslationSupported {
		t.Skip("no bundled runtime")
	}
	a := translationLifecycleFixture()
	a.desk = &desk{a: a, shown: true}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	tr := &bundledTranslationLifecycle{ready: true, cycle: &translationCycle{cancel: cancel}}
	launches := 0
	var nextCancel context.CancelFunc
	tr.launch = func(m2m bool) {
		launches++
		_, nextCancel = context.WithCancel(context.Background())
		tr.cycle = &translationCycle{cancel: nextCancel, m2m: m2m}
	}
	defer func() {
		if nextCancel != nil {
			nextCancel()
		}
	}()
	a.translationLifecycle = tr
	// Finished real translation, surface still visible.
	a.pl.SetLyrics([]lyrics.Line{{Text: "Synthetic original.", Translation: "Synthetic result."}})
	a.syncTranslationDemand()
	if ctx.Err() != context.Canceled || tr.ready || !a.pl.HasLyricsTranslation() || launches != 0 {
		t.Fatalf("idle release failed: canceled=%v ready=%t translation=%t launches=%d", ctx.Err(), tr.ready, a.pl.HasLyricsTranslation(), launches)
	}
	// A new track arrives while the old worker is being reaped.
	a.pl.Cue([]spotify.Track{{ID: "next-offline-fixture"}})
	a.pl.SetLyricsPending()
	a.syncTranslationDemand()
	if launches != 0 {
		t.Fatal("launched worker before lyrics are loaded")
	}
	a.pl.SetLyrics([]lyrics.Line{{Text: "Next synthetic original."}})
	a.syncTranslationDemand()
	if launches != 0 {
		t.Fatal("overlapped worker teardown")
	}
	// The production completion callback clears cycle only after reaping.
	tr.cycle = nil
	a.syncTranslationDemand()
	if launches != 1 || tr.cycle == nil {
		t.Fatalf("uncached lyrics did not start a worker: %d", launches)
	}
	a.syncTranslationDemand()
	if launches != 1 {
		t.Fatal("duplicate worker launch")
	}
}
