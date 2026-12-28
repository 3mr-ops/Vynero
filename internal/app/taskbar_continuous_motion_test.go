package app

import (
	"bytes"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/lyrics"
)

// A held final authored cue must outlast inaccurate line-level metadata.
func TestTaskbarLyricHeldWordOutlastsMetadata(t *testing.T) {
	l := dissolveSmoothFixture("Amber cedar")
	l.End = l.At + time.Second
	last := l.Words[len(l.Words)-1]
	pos := last.Start + (last.End-last.Start)/2
	if f := taskbarLyricAt([]lyrics.Line{l}, pos); f.text == "" {
		t.Fatal("cut off final authored word")
	}
	if end := taskbarFlowEnd(&taskbarPhraseCache{timed: true}, l, nil, l.At); end != last.End {
		t.Fatal("motion froze while final word still singing", end)
	}
}

// Every selectable style must actually change through the middle of a
// long held word, not just during a short entrance. Distinct trajectories
// must remain different, including after the first two seconds.
func TestTaskbarFourContinuousLyricStyles(t *testing.T) {
	modes := []string{"", "lift", "glide", "pulse"}
	texts := []string{"Amber cedar stone", "نور زَهْرة هادئ"}
	for _, txt := range texts {
		l := dissolveSmoothFixture(txt)
		for i := range l.Words {
			l.Words[i].Start = l.At + time.Duration(i)*2*time.Second
			l.Words[i].End = l.Words[i].Start + 2*time.Second
		}
		var signatures [][]byte
		for _, mode := range modes {
			var cache taskbarPhraseCache
			pos := l.At + 2100*time.Millisecond
			builds, paints := 0, 0
			playing := true
			v := ui.NewTesterWith(func(c *ui.Context) {
				builds++
				c.Root().Background(ui.Transparent).Clip()
				drawTaskbarReadoutClock(c, &cache, l, nil, pos, 1, 360, 36, "clear", "", "", mode, taskbarLyricArtwork{}, playing, 1, func() time.Duration { paints++; return pos })
			}, 360, 36, ui.TesterOptions{Dark: true, RefreshHz: 120, Now: time.Unix(700, 0)})
			original := bytes.Clone(v.Image().Pix)
			b0, p0 := builds, paints
			distinct := 0
			prior := bytes.Clone(original)
			step := time.Second/120 + time.Nanosecond
			for range 120 {
				pos += step
				v.Advance(step)
				im := v.Image().Pix
				if !bytes.Equal(prior, im) {
					distinct++
					copy(prior, im)
				}
			}
			if paints-p0 < 118 || builds != b0 || distinct < 15 || bytes.Equal(original, v.Image().Pix) {
				t.Fatalf("%q %q: not flowing through sustained cue, paints=%d builds=%d distinct=%d", txt, mode, paints-p0, builds-b0, distinct)
			}
			frame := bytes.Clone(v.Image().Pix)
			for _, sig := range signatures {
				if bytes.Equal(sig, frame) {
					t.Fatalf("%q same pixels as another motion", mode)
				}
			}
			signatures = append(signatures, frame)
			playing = false
			v.Frame()
			still := bytes.Clone(v.Image().Pix)
			p0 = paints
			b0 = builds
			v.Advance(time.Second)
			if paints != p0 || builds != b0 || !bytes.Equal(still, v.Image().Pix) {
				t.Fatal("paused flow still animates")
			}
		}
	}
}

// Explicit opt-in visual proof: these are real taskbar painter raster frames,
// using three synthetic authored words and two scripts, with no audio.
func TestTaskbarContinuousPreviewFrames(t *testing.T) {
	dir := os.Getenv("NM_TASKBAR_FLOW_PREVIEW")
	if dir == "" {
		t.Skip("set NM_TASKBAR_FLOW_PREVIEW to render the specimen")
	}
	epochs := []struct{ lang, text, next string }{{"en", "Amber cedar stone", "Silver lanterns glow"}, {"ar", "نور زَهْرة هادئ", "ضوء مصباح صغير"}}
	for _, item := range epochs {
		l := dissolveSmoothFixture(item.text)
		next := dissolveSmoothFixture(item.next)
		l.At, l.End = 0, 4*time.Second
		next.At, next.End = 4*time.Second, 8*time.Second
		reset := func() {
			for i := range l.Words {
				l.Words[i].Start = time.Duration(i) * 1250 * time.Millisecond
				l.Words[i].End = l.Words[i].Start + 1250*time.Millisecond
			}
			for i := range next.Words {
				next.Words[i].Start = next.At + time.Duration(i)*1250*time.Millisecond
				next.Words[i].End = next.Words[i].Start + 1250*time.Millisecond
			}
		}
		reset()
		for i, mode := range []string{"", "lift", "glide", "pulse"} {
			sub := filepath.Join(dir, fmt.Sprintf("mode%d-%s", i, item.lang))
			if err := os.MkdirAll(sub, 0755); err != nil {
				t.Fatal(err)
			}
			var cache taskbarPhraseCache
			pos := time.Duration(0)
			v := ui.NewTesterWith(func(c *ui.Context) {
				c.Root().Background(ui.Hex("#2D3543")).Clip()
				line := l
				following := &next
				if pos >= next.At {
					line = next
					following = nil
				}
				drawTaskbarReadoutClock(c, &cache, line, following, pos, 1, 360, 42, "frost", "", "", mode, taskbarLyricArtwork{}, true, 1, func() time.Duration { return pos })
			}, 360, 42, ui.TesterOptions{Dark: true, RefreshHz: 30, Now: time.Unix(700, 0)})
			// Rebuild only on explicit actual cue/line boundaries so the specimen
			// cannot conceal reflow or create invented highlights. Real poses use
			// the same retained paint callback as the installed overlay.
			prevBucket := -2
			for f := 0; f < 150; f++ {
				pos = time.Duration(f) * time.Second / 30
				line := l
				if pos >= next.At {
					line = next
				}
				_, active := taskbarWordPieces(line, pos)
				bucket := active
				if pos >= next.At {
					bucket += 100
				}
				if bucket != prevBucket {
					v.Frame()
					prevBucket = bucket
				} else {
					v.Advance(time.Second/30 + time.Nanosecond)
				}
				pngFile := filepath.Join(sub, fmt.Sprintf("%03d.png", f))
				file, err := os.Create(pngFile)
				if err != nil {
					t.Fatal(err)
				}
				if err := png.Encode(file, v.Image()); err != nil {
					file.Close()
					t.Fatal(err)
				}
				file.Close()
			}
		}
	}
}
