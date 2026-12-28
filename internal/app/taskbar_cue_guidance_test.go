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

func visibleBright(im *image.RGBA) (n int, xc float64) {
	for y := 0; y < im.Bounds().Dy(); y++ {
		for x := 0; x < im.Bounds().Dx(); x++ {
			v := im.RGBAAt(x, y)
			if v.R > 210 && v.G > 210 && v.B > 210 {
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

// Check the actual strip raster, not just its span metadata: the sole bright neutral token must move on playback and rewind.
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
				n, cx := visibleBright(v.Image())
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
				if timed && s.Color.A == 255 {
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

// Default Dissolve really paints words in the taskbar raster, including the
// native Arabic shape, and retains geometry while changing only their ink.
func TestTaskbarDesktopDissolveRaster(t *testing.T) {
	for _, txt := range []string{"Cedar amber stone", "ضوء زهرة بيت"} {
		l := lyrics.Line{Text: txt, At: time.Second, End: 9 * time.Second, Timed: true}
		for i, w := range strings.Fields(txt) {
			l.Words = append(l.Words, lyrics.Word{Text: w, Start: time.Duration(1+2*i) * time.Second, End: time.Duration(3+2*i) * time.Second})
		}
		next := lyrics.Line{Text: "Silver waters", At: 9 * time.Second, End: 12 * time.Second}
		for _, width := range []int{180, 360} {
			var cache taskbarPhraseCache
			var wait time.Duration
			at := 2 * time.Second
			v := ui.NewTesterWith(func(c *ui.Context) {
				c.Root().Background(ui.Hex("#12151B"))
				wait = drawTaskbarReadout(c, &cache, l, &next, at, 1, float32(width), 32, "frost", "", "", "", taskbarLyricArtwork{}, true)
			}, width, 32, ui.TesterOptions{Dark: true})
			var centers [3]float64
			for i, tm := range []time.Duration{2300 * time.Millisecond, 4 * time.Second, 6 * time.Second} {
				at = tm
				v.Frame()
				n, x := visibleBright(v.Image())
				// For this opaque dark plate, only the authored current
				// word can reach full white after its brief entrance.
				if n < 3 || !v.HasText(l.Words[i].Text) || cache.dissolve.layout == nil {
					t.Fatalf("%q %d/%d no current native ink, n=%d, labels=%q", txt, width, i, n, v.Texts())
				}
				centers[i] = x
				if width == 360 {
					lang := "en"
					if containsArabicTaskbar(txt) {
						lang = "ar"
					}
					saveTestFrame(t, v, "dissolve-native-"+lang+string(rune('0'+i))+".png")
				}
			}
			if containsArabicTaskbar(txt) {
				centers[0], centers[2] = centers[2], centers[0]
			}
			if centers[1] < centers[0]+4 || centers[2] < centers[1]+4 {
				t.Fatalf("wrong bright word order %q %v", txt, centers)
			}
			at = 4050 * time.Millisecond
			v.Frame()
			layout := cache.dissolve.layout
			at += 100 * time.Millisecond
			v.Frame()
			if layout != cache.dissolve.layout || wait <= taskbarCueTick {
				t.Fatal("steady word continually reshapes or repaints:", wait)
			}
			// Reduced motion and pauses should not continue a dissolve.
			v.SetPreferences(ui.Preferences{ReduceMotion: true})
			v.Frame()
			if wait != 0 {
				t.Fatal("reduced motion requested dissolve", wait)
			}
		}
	}
}

// The actual desktop ease is used, not a guessed karaoke progress. A word
// stays dim until its real timestamp, bright inside, and softens afterward.
func TestTaskbarDissolveEnvelope(t *testing.T) {
	w := lyrics.Word{Text: "Cedar", Start: time.Second, End: 2 * time.Second}
	before, _ := taskbarWordFade(w, w.Start-time.Millisecond)
	rising, _ := taskbarWordFade(w, w.Start+25*time.Millisecond)
	bright, _ := taskbarWordFade(w, w.Start+150*time.Millisecond)
	falling, _ := taskbarWordFade(w, w.End+70*time.Millisecond)
	end, _ := taskbarWordFade(w, w.End+250*time.Millisecond)
	if !(before < rising && rising < bright && bright > .95 && bright > falling && falling > end && end < .60) {
		t.Fatalf("bad real authored cue ink %.2f %.2f %.2f %.2f %.2f", before, rising, bright, falling, end)
	}
}
