package app

import (
	"github.com/egoist/mygo/ui"
	"math"
	"strings"
	"testing"
	"time"
	"vinyl/internal/lyrics"
	"vinyl/internal/spotify"
)

func TestFocusedLineHandoffKeepsRowGeometry(t *testing.T) {
	for _, lang := range []string{"en", "ar"} {
		t.Run(lang, func(t *testing.T) {
			testLanguage(t, lang)
			a := newTestApp()
			a.settings = defaultSettings()
			a.settings.LyricsStyle = "focused"
			a.pl.Cue([]spotify.Track{{ID: "handoff-fixture", Duration: 90000}})
			words := []string{"Cedar ", "silvery-green-silver-green-silver-green-silver-green ", "lantern ", "meadow"}
			if lang == "ar" {
				words = []string{"\u0627\u0644\u0641\u062c\u0631 ", "\u0627\u0644\u0645\u0635\u0628\u0627\u062d-\u0627\u0644\u0645\u0635\u0628\u0627\u062d-\u0627\u0644\u0645\u0635\u0628\u0627\u062d ", "\u0627\u0644\u0646\u0647\u0631 ", "\u0627\u0644\u0644\u064a\u0644"}
			}
			var lines []lyrics.Line
			for i := range 5 {
				prefix := []string{"One ", "Two ", "Three ", "Four ", "Five "}[i]
				if lang == "ar" {
					prefix = []string{"\u0623 ", "\u0628 ", "\u062c ", "\u062f ", "\u0647 "}[i]
				}
				at := time.Duration(i) * 4 * time.Second
				l := lyrics.Line{Text: prefix + strings.Join(words, ""), At: at, End: at + 4*time.Second, Timed: true}
				all := append([]string{prefix}, words...)
				for j, w := range all {
					l.Words = append(l.Words, lyrics.Word{Text: w, Start: at + time.Duration(j)*800*time.Millisecond, End: at + time.Duration(j+1)*800*time.Millisecond})
				}
				lines = append(lines, l)
			}
			a.pl.SetLyrics(lines)
			out := &findTestOutput{position: 7900 * time.Millisecond}
			a.pl.AttachFixtureOutput(out)
			v := ui.NewTesterWith(func(c *ui.Context) { c.Root().Background(ui.Hex("#14161a")); a.lyricsPane(c, a.pl.Current(), 560) }, 520, 560, ui.TesterOptions{Dark: true, RefreshHz: 120})
			v.Frame()
			v.Advance(1200 * time.Millisecond)
			// Measure actual semantic row bounds frame by frame across the
			// line handoff. A wrap/row-height swap is a full-line jump.
			var prev ui.Rect
			for step := 0; step < 110; step++ {
				out.position = 7900*time.Millisecond + time.Duration(step)*time.Second/120
				v.Advance(time.Second / 120)
				r, ok := v.Find(lines[2].Text)
				if !ok {
					t.Fatal("incoming lyric row disappeared")
				}
				if step > 0 {
					dy := math.Abs(float64(r.Y - prev.Y))
					dh := math.Abs(float64(r.H - prev.H))
					if dy > 10 || dh > 10 {
						t.Fatalf("jump at %v: y %.1f->%.1f, height %.1f->%.1f", out.position, prev.Y, r.Y, prev.H, r.H)
					}
				}
				prev = r
			}
			if a.lyricAt != 2 {
				t.Fatalf("active index %d", a.lyricAt)
			}
		})
	}
}

func TestFocusedLinePromotionDoesNotFlashDim(t *testing.T) {
	for _, lang := range []string{"en", "ar"} {
		t.Run(lang, func(t *testing.T) {
			testLanguage(t, lang)
			a := newTestApp()
			a.settings = defaultSettings()
			a.settings.LyricsStyle = "focused"
			a.pl.Cue([]spotify.Track{{ID: "promotion-fixture", Duration: 90000}})
			words := []string{"Cedar ", "Lantern ", "Meadow"}
			if lang == "ar" {
				words = []string{"\u0627\u0644\u0641\u062c\u0631 ", "\u0627\u0644\u0645\u0635\u0628\u0627\u062d ", "\u0627\u0644\u0646\u0647\u0631"}
			}
			line := lyrics.Line{Text: strings.Join(words, ""), At: 2 * time.Second, End: 5 * time.Second, Timed: true}
			for i, w := range words {
				line.Words = append(line.Words, lyrics.Word{Text: w, Start: time.Duration(i+2) * time.Second, End: time.Duration(i+3) * time.Second})
			}
			a.pl.SetLyrics([]lyrics.Line{line})
			out := &findTestOutput{position: 1900 * time.Millisecond}
			a.pl.AttachFixtureOutput(out)
			v := ui.NewTesterWith(func(c *ui.Context) { c.Root().Background(ui.Hex("#000000")); a.lyricsPane(c, a.pl.Current(), 360) }, 720, 360, ui.TesterOptions{Dark: true, RefreshHz: 120})
			v.Frame()
			v.Advance(650 * time.Millisecond)
			ink := func() int64 {
				im := v.Image()
				var sum int64
				for y := 0; y < im.Bounds().Dy(); y++ {
					for x := 0; x < im.Bounds().Dx(); x++ {
						sum += int64(im.RGBAAt(x, y).R)
					}
				}
				return sum
			}
			before := ink()
			if before < 10000 {
				t.Fatalf("missing waiting text: %d", before)
			}
			out.position = 2001 * time.Millisecond
			v.Frame()
			after := ink()
			if float64(after)/float64(before) < .88 {
				t.Fatalf("incoming line flashed dim at cue: %d -> %d", before, after)
			}
			t.Logf("incoming rendered ink before=%d after=%d", before, after)
		})
	}
}
