package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/lyrics"
)

func dissolveSmoothFixture(text string) lyrics.Line {
	l := lyrics.Line{Text: text, At: time.Second, End: 9 * time.Second, Timed: true}
	l.Words = lyrics.SpreadWords(l.Text, l.At, l.End)
	return l
}

// Warmed software raster at 120 Hz, on the real strip's paint-only entry.
// Loop inside the same authored entrance to measure active, not idle frames.
func BenchmarkTaskbarDissolveRetainedReadout(b *testing.B) {
	for _, bg := range []string{"clear", "frost"} {
		b.Run(bg, func(b *testing.B) {
			l := dissolveSmoothFixture("مصباح Amber هادئ")
			var cache taskbarPhraseCache
			at := l.At
			builds, paints := 0, 0
			v := ui.NewTesterWith(func(c *ui.Context) {
				builds++
				c.Root().Background(ui.Hex("#404450"))
				drawTaskbarReadoutClock(c, &cache, l, nil, at, 1, 360, 36, bg, "", "", "", taskbarLyricArtwork{}, true, 1, func() time.Duration { paints++; return at })
			}, 360, 36, ui.TesterOptions{Dark: true, RefreshHz: 120, Now: time.Unix(700, 0)})
			step := time.Second/120 + time.Nanosecond
			for i := 0; i < 60; i++ {
				at = l.At + time.Duration(i)*step
				v.Advance(step)
			}
			b0, p0 := builds, paints
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				at = l.At + time.Duration(i%60)*step
				v.Advance(step)
			}
			b.StopTimer()
			if paints-p0 < b.N || builds != b0 {
				b.Fatalf("%d active frames, %d rebuilds", paints-p0, builds-b0)
			}
		})
	}
}
