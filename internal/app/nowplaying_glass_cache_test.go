package app

import (
	"testing"
	"time"
)

func TestNowPlayingGlassUsesCachedBackdrop(t *testing.T) {
	a, v, _ := playingApp()
	a.nowPlaying = true
	a.npPane = paneLyrics
	a.settings.AppTheme = ""
	a.settings.LyricsVisualizer = "album"
	a.settings.LyricsTheme = "cover"
	a.settings.Fog = true
	a.settings.GlassIntensity = .5
	v.Frame()
	v.Advance(npSettle)
	cache := &a.backdropCache
	if !cache.glassActive || cache.canvas == nil || !cache.fog {
		t.Fatal("normal Now Playing did not cache glass with fog")
	}
	before := cache.lastCanvasPaint
	v.Advance(100 * time.Millisecond)
	if cache.lastCanvasPaint != before {
		t.Fatal("software static backdrop unexpectedly recomputed")
	}
	a.settings.GlassIntensity = 0
	v.Frame()
	v.Advance(npSettle)
	if cache.glassActive || cache.lastCanvasPaint == before {
		t.Fatal("glass removal failed to invalidate cached backdrop")
	}
	a.settings.GlassIntensity = .5
	v.Frame()
	v.Advance(npSettle)
	if !cache.glassActive || cache.canvas == nil {
		t.Fatal("glass toggle failed to restore cached backdrop")
	}
}
