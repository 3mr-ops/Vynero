package app

import (
	"image"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/lyrics"
)

// One syllable split in a connected word must not downgrade its whole line; a gap inside it must stay unlit.
func TestTaskbarRealGroupedSyllablesAndGap(t *testing.T) {
	s := time.Second
	l := lyrics.Line{Text: "نور ثم بيت", Timed: true, Words: []lyrics.Word{{Text: "ن", Start: s, End: 1500 * time.Millisecond}, {Text: "ور", Start: 1800 * time.Millisecond, End: 2 * s}, {Text: "ثم", Start: 2 * s, End: 3 * s}, {Text: "بيت", Start: 3 * s, End: 4 * s}}}
	for _, tc := range []struct {
		at   time.Duration
		want string
	}{{s, "نور"}, {1600 * time.Millisecond, ""}, {1850 * time.Millisecond, "نور"}, {2 * s, "ثم"}, {3 * s, "بيت"}, {4 * s, ""}} {
		p, i, ok := taskbarAlignedPieces(l, tc.at)
		if !ok {
			t.Fatalf("lost cues at %s", tc.at)
		}
		got := ""
		if i >= 0 {
			got = p[i].text
		}
		if got != tc.want {
			t.Fatalf("%s got %q", tc.at, got)
		}
		var b strings.Builder
		for _, it := range p {
			b.WriteString(it.text)
		}
		if b.String() != l.Text {
			t.Fatal("changed original text")
		}
	}
	l.Words[1].Text = "unmatched"
	_, _, ok := taskbarAlignedPieces(l, s)
	if ok {
		t.Fatal("fabricated cue for mismatched text")
	}
}

func visibleAmber(im *image.RGBA) (n int, xc float64) {
	for y := 0; y < im.Bounds().Dy(); y++ {
		for x := 0; x < im.Bounds().Dx(); x++ {
			v := im.RGBAAt(x, y)
			if v.R > 192 && v.G > 158 && int(v.R)-int(v.B) > 40 {
				n++
				xc += float64(x)
			}
		}
	}
	if n > 0 {
		xc /= float64(n)
	}
	return
}

// Check the actual strip raster, not just its span metadata: the sole bright amber token must move on playback and rewind.
func TestTaskbarCueGuidanceRaster(t *testing.T) {
	for _, txt := range []string{"Cedar amber stone", "ضوء زهرة بيت"} {
		l := lyrics.Line{Text: txt, At: 0, End: 6 * time.Second, Timed: true}
		ws := strings.Fields(txt)
		for i, w := range ws {
			l.Words = append(l.Words, lyrics.Word{Text: w, Start: time.Duration(i) * 2 * time.Second, End: time.Duration(i+1) * 2 * time.Second})
		}
		var cache taskbarPhraseCache
		at := time.Second
		for _, width := range []int{180, 360} {
			v := ui.NewTesterWith(func(c *ui.Context) {
				c.Root().Background(ui.Hex("#12151B"))
				drawTaskbarReadout(c, &cache, l, nil, at, 1, float32(width), 32, "frost", "", "", "still", taskbarLyricArtwork{}, false)
			}, width, 32, ui.TesterOptions{Dark: true, Preferences: ui.Preferences{ReduceMotion: true}})
			var x [3]float64
			for _, k := range []int{2, 0, 1} {
				at = time.Duration(2*k+1) * time.Second
				v.Frame()
				n, cx := visibleAmber(v.Image())
				if n < 3 {
					t.Fatalf("%q cue %d no current ink: %d", txt, k, n)
				}
				x[k] = cx
			}
			if containsArabicTaskbar(txt) {
				x[0], x[2] = x[2], x[0]
			}
			if x[1] < x[0]+4 || x[2] < x[1]+4 {
				t.Fatalf("highlight did not track singing in reading order %s at %d: %v", txt, width, x)
			}
		}
	}
}

// A timed middle cue uses context, a single solo word, or an already-sung trail; line-only cues do not gain synthetic highlights.
func TestTaskbarPresentationActualReadout(t *testing.T) {
	l := lyrics.Line{Text: "Cedar amber stone", Timed: true, At: 0, End: 6 * time.Second, Words: []lyrics.Word{{Text: "Cedar", Start: 0, End: 2 * time.Second}, {Text: "amber", Start: 2 * time.Second, End: 4 * time.Second}, {Text: "stone", Start: 4 * time.Second, End: 6 * time.Second}}}
	next := lyrics.Line{Text: "Silver waters", At: 6 * time.Second, End: 10 * time.Second}
	for _, timed := range []bool{true, false} {
		l.Timed = timed
		for _, m := range []string{"", "focus", "signal"} {
			var cache taskbarPhraseCache
			v := ui.NewTesterWith(func(c *ui.Context) {
				c.Root().Background(ui.Hex("#16171A"))
				drawTaskbarReadout(c, &cache, l, &next, 3*time.Second, 1, 360, 42, "frost", m, "", "still", taskbarLyricArtwork{}, false)
			}, 360, 42, ui.TesterOptions{Dark: true})
			v.Frame()
			var text strings.Builder
			marked := 0
			for _, s := range cache.spans {
				text.WriteString(s.Text)
				if s.Background.A != 0 {
					marked++
				}
			}
			got := strings.TrimSpace(text.String())
			if timed {
				want := map[string]string{"": l.Text, "focus": "amber", "signal": "Cedar amber"}[m]
				if got != want || marked != 1 {
					t.Fatalf("%s %q expected %q, marked=%d", m, got, want, marked)
				}
			} else if marked != 0 || got != l.Text || v.HasText(next.Text) != (m == "") {
				t.Fatalf("bad actual line-only guidance %q %q %v", m, got, v.Texts())
			}
			kind := "line"
			if timed {
				kind = "word"
			}
			saveTestFrame(t, v, "cue-"+kind+"-"+m+".png")
		}
	}
}
