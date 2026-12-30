package app

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"strings"
	"testing"
	"time"
	"vinyl/internal/lyrics"
	"vinyl/internal/spotify"
)

// Native Now Playing route, high glow at the exact end of a word wrapped
// over visual rows. Compare edge pixels against the waiting (dim) frame,
// so the actual background is canceled rather than counting it as ink.
func TestFocusedFullViewGlowHasInkGutter(t *testing.T) {
	for _, lang := range []string{"en", "ar"} {
		t.Run(lang, func(t *testing.T) {
			testLanguage(t, lang)
			a := newTestApp()
			a.settings = defaultSettings()
			a.settings.AppTheme = "velvet-room"
			a.settings.LyricsStyle = "focused"
			a.settings.LyricsVisualizer = "album"
			a.settings.LyricsTheme = "cover"
			a.nowPlaying = true
			a.npPane = paneLyrics
			a.pl.Cue([]spotify.Track{{ID: "focus-glow-test", Name: "Synthetic demo", Duration: 90000}})
			words := []string{"A quiet corner welcomes ", "silvery-green-silver-green-silver-green-silver-green-silver", " afternoon"}
			if lang == "ar" {
				words = []string{"\u0636\u0648\u0621 \u0627\u0644\u0641\u062c\u0631 \u0627\u0644\u0647\u0627\u062f\u0626 ", "\u0627\u0644\u0645\u0635\u0628\u0627\u062d-\u0627\u0644\u0645\u0635\u0628\u0627\u062d-\u0627\u0644\u0645\u0635\u0628\u0627\u062d-\u0627\u0644\u0645\u0635\u0628\u0627\u062d-\u0627\u0644\u0645\u0635\u0628\u0627\u062d", " \u0628\u0639\u064a\u062f"}
			}
			l := lyrics.Line{Text: strings.Join(words, ""), At: 0, End: 12 * time.Second, Timed: true}
			for i, w := range words {
				l.Words = append(l.Words, lyrics.Word{Text: w, Start: time.Duration(i) * 4 * time.Second, End: time.Duration(i+1) * 4 * time.Second})
			}
			a.pl.SetLyrics([]lyrics.Line{l})
			o := &findTestOutput{position: 4 * time.Second}
			a.pl.AttachFixtureOutput(o)
			v := ui.NewTester(a.view, 1360, 900)
			v.Frame()
			v.Advance(650 * time.Millisecond)
			r, ok := v.Find(l.Text)
			if !ok {
				t.Fatal("wrapped lyric missing")
			}
			if r.H < 60 {
				t.Fatalf("fixture did not wrap: %+v", r)
			}
			waiting := v.Image()
			// Capture the full original glow and a part of its slow release.
			for _, pos := range []time.Duration{8*time.Second - 10*time.Millisecond, 8*time.Second + 150*time.Millisecond} {
				o.position = pos
				v.Frame()
				v.Advance(100 * time.Millisecond)
				now := v.Image()
				edge, body := 0, 0
				for y := max(0, int(r.Y+4)); y < min(now.Bounds().Dy(), int(r.Y+r.H-4)); y++ {
					for x := max(0, int(r.X)); x < min(now.Bounds().Dx(), int(r.X+r.W)); x++ {
						d := int(now.RGBAAt(x, y).R) - int(waiting.RGBAAt(x, y).R)
						if x <= int(r.X+1) || x >= int(r.X+r.W-2) {
							edge = max(edge, d)
						}
						if d > 20 {
							body++
						}
					}
				}
				if edge > 2 || body < 100 {
					t.Fatalf("bright/glow ink at scroll edge (max delta=%d, interior changed=%d)", edge, body)
				}
				saveTestFrame(t, v, fmt.Sprintf("focused-glow-%s-%d.png", lang, pos.Milliseconds()))
				t.Logf("%s / %v: edge delta %d, interior ink changes %d", lang, pos, edge, body)
			}
		})
	}
}
