package app

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/lyrics"
	"vinyl/internal/spotify"
)

func wrappedLyricsFixture(t *testing.T, width int, words []string, reduced bool) (*ui.Tester, *findTestOutput) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.LyricsStyle = "focused"
	a.pl.Cue([]spotify.Track{{ID: "lyric-wrap", Duration: 90000}})
	l := lyrics.Line{Text: strings.Join(words, ""), End: 80 * time.Second, Timed: true}
	for i, s := range words {
		l.Words = append(l.Words, lyrics.Word{Text: s, Start: time.Duration(i) * 4 * time.Second, End: time.Duration(i+1) * 4 * time.Second})
	}
	a.pl.SetLyrics([]lyrics.Line{l})
	out := &findTestOutput{position: 6 * time.Second}
	a.pl.AttachFixtureOutput(out)
	view := ui.NewTesterWith(func(c *ui.Context) {
		c.Root().Background(ui.Hex("#1B2432"))
		// Delimit the real scroll viewport, showing whether its left edge chops ink.
		ui.Column(c).Width(float32(width)).AlignSelf(ui.Center).FillHeight().Background(ui.RGB(0, 0, 0)).Children(func() {
			a.lyricsPane(c, a.pl.Current(), 250)
		})
	}, width+80, 250, ui.TesterOptions{Dark: true, RefreshHz: 90, Preferences: ui.Preferences{ReduceMotion: reduced}})
	view.Advance(time.Second)
	return view, out
}

// A timed span can wrap from the end of one visual row onto the start of
// the next one. Its sung letters must never scale out past the scroll clip.
func TestAnimatedWrappedLyricsEdge(t *testing.T) {
	for _, tc := range []struct {
		name  string
		words []string
	}{
		{"english", []string{"A quieter corner welcomes ", "silvery-green-silver-green-silver", " afternoon"}},
		{"arabic", []string{"المكتبة الهادئة ترحب ", "بالمكتبة-الهادئة-بالمكتبة-الهادئة-بالمكتبة", " اليوم"}},
		{"mixed", []string{"المكتبة الهادئة ترحب ", "silvery-green-silver-green-silver", " اليوم"}},
	} {
		for _, w := range []int{380, 460, 540, 660} {
			t.Run(fmt.Sprintf("%s-%d", tc.name, w), func(t *testing.T) {
				for _, reduced := range []bool{false, true} {
					view, out := wrappedLyricsFixture(t, w, tc.words, reduced)
					previous, ok := view.Find(strings.Join(tc.words, ""))
					if !ok {
						t.Fatal("lyric geometry not available")
					}
					for _, pos := range []time.Duration{5 * time.Second, 6 * time.Second, 8*time.Second - 10*time.Millisecond, 8*time.Second + 150*time.Millisecond} {
						out.position = pos
						// Only the song clock advances while the word paints.
						view.Advance(100 * time.Millisecond)
						if got, ok := view.Find(strings.Join(tc.words, "")); !ok || got != previous {
							t.Fatalf("highlight moved lyric layout/interaction box: %+v -> %+v", previous, got)
						}
						im := view.Image()
						left, right, body := 0, 0, 0
						for y := 0; y < 250; y++ {
							if im.RGBAAt(40, y).R > 2 {
								left++
							}
							if im.RGBAAt(w+39, y).R > 2 {
								right++
							}
							for x := 40; x < w+40; x++ {
								if im.RGBAAt(x, y).R > 129 {
									body++
								}
							}
						}
						if pos == 8*time.Second-10*time.Millisecond && !reduced {
							saveTestFrame(t, view, fmt.Sprintf("wrapped-%s-%d.png", tc.name, w))
						}
						// Neither glyphs nor glow may visibly reach the hard
						// scroll scissor, nor may a fix discard the word.
						if left > 0 || right > 0 || body < 1000 {
							t.Fatalf("%v reduced=%t: glyph/glow pixels clipped at viewport edge (left %d, right %d, visible %d)", pos, reduced, left, right, body)
						}
					}
				}
			})
		}
	}
}
