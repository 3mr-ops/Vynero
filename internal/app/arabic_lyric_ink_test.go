package app

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/lyrics"
	"vinyl/internal/spotify"
)

func joiningInkFixture(words []string, reduced bool, width int) (*ui.Tester, *findTestOutput) {
	a := newTestApp()
	a.settings = defaultSettings()
	// Classic keeps waiting words visible; Focused intentionally hides
	// them until their authored cue (covered by the focused reveal test).
	a.settings.LyricsStyle = ""
	a.pl.Cue([]spotify.Track{{ID: "arabic-joining-ink", Duration: 90000}})
	l := lyrics.Line{Text: strings.Join(words, ""), End: 24 * time.Second, Timed: true}
	for i, s := range words {
		l.Words = append(l.Words, lyrics.Word{Text: s, Start: time.Duration(i) * 4 * time.Second, End: time.Duration(i+1) * 4 * time.Second})
	}
	a.pl.SetLyrics([]lyrics.Line{l})
	out := &findTestOutput{position: 2 * time.Second}
	a.pl.AttachFixtureOutput(out)
	view := ui.NewTesterWith(func(c *ui.Context) {
		c.Root().Background(ui.RGB(0, 0, 0))
		a.lyricsPane(c, a.pl.Current(), 180)
	}, width, 180, ui.TesterOptions{Dark: true, RefreshHz: 90, Preferences: ui.Preferences{ReduceMotion: reduced}})
	view.Advance(time.Second)
	return view, out
}

// Overlapping letters in the waiting part of a word-timed line must not
// become more opaque than the waiting words themselves when a neighbor scales.
func TestArabicLyricJoiningStrokesDoNotLightUp(t *testing.T) {
	for _, tc := range []struct {
		name, word string
		reduced    bool
	}{
		{"animated", "متين", false}, {"reduced-motion", "متين", true}, {"marks", "مَتِين", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			words := []string{"مكتب ", tc.word + " ", tc.word + " ", tc.word}
			const width = 540
			view, _ := joiningInkFixture(words, tc.reduced, width)
			saveTestFrame(t, view, "joining-"+tc.name+".png")
			im := view.Image()
			// Only the first (rightmost) word should be growing and glowing. Leave
			// it a generous margin, and count both opacity and coverage to rule
			// out accidentally passing by hiding or clipping the waiting words.
			var peak, seams, body int
			for y := 0; y < 180; y++ {
				for x := 0; x < width-175; x++ {
					v := int(im.RGBAAt(x, y).R)
					peak = max(peak, v)
					if v > 119 {
						seams++
					}
					if v > 95 {
						body++
					}
				}
			}
			if seams != 0 || body < 80 {
				t.Fatalf("waiting word ink: peak %d, %d seam pixels, %d body; expected peak <= 119 and visible ink", peak, seams, body)
			}
			t.Logf("peak %d; %d ink pixels", peak, body)
		})
	}
}
