package app

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The taskbar cannot leave a desktop-sized exit animation alive after the
// next cue replaces its text. Finish the decorative tail, but never fade a
// final authored word while it is still sung.
func TestTaskbarDissolveTailFitsActualHandoff(t *testing.T) {
	f := deskFade{at: time.Second, change: 5 * time.Second, enters: true, n: 5}
	for i := range f.n {
		_, before := taskbarDissolveWord(f, i, 4500*time.Millisecond)
		if before != 0 {
			t.Fatal("future word already fades", before)
		}
		f.pos = 5*time.Second - 5*time.Millisecond
		_, end := taskbarDissolveWord(f, i, 4500*time.Millisecond)
		if end < .99 {
			t.Fatalf("word %d still has a visible tail immediately before replacement: %.3f", i, end)
		}
		_, held := taskbarDissolveWord(f, i, 5*time.Second)
		if held != 0 {
			t.Fatal("faded before authored final note")
		}
		f.pos = 4 * time.Second
	}
	// No replacement cue for an extended instrumental/final interval.
	l := dissolveSmoothFixture("Cedar stone")
	if got := taskbarDeskFade(&taskbarPhraseCache{}, l, nil, l.At, l.At).change; got != l.End+time.Second {
		t.Fatal("missing final readout fade", got)
	}
	pages := taskbarPhraseCache{pages: []string{"Cedar", "stone"}, bucket: 0}
	if got := taskbarDeskFade(&pages, l, nil, l.At, l.At).change; got != l.At+(l.End-l.At)/2 {
		t.Fatal("missing long-line page fade", got)
	}
	pages.bucket = 1
	cue := l.At + (l.End-l.At)/2
	if got := taskbarDeskFade(&pages, l, nil, cue, cue).change; got != l.End+time.Second {
		t.Fatal("last page loses actual exit", got)
	}

}

// The selected phrase is measured by a real unwrapped native layout.
// A long mixed-script last word and short taskbar must stay in one row;
// changing cues or dimensions may not drop the sung word at the end.
func TestTaskbarDissolveLongFinalWordFit(t *testing.T) {
	for _, txt := range []string{"Cedar Amber exceptionallylongword", "نور أضواء استمراريةموسيقىهادئة", "نور Amber أَطْلَعَتْنَاوَأَضَاءَتْ"} {
		l := dissolveSmoothFixture(txt)
		last := l.Words[len(l.Words)-1]
		pos := (last.Start + last.End) / 2
		for _, size := range [][2]int{{120, 24}, {180, 30}, {360, 42}} {
			var cache taskbarPhraseCache
			v := ui.NewTesterWith(func(c *ui.Context) {
				c.Root().Background(ui.Transparent).Clip()
				drawTaskbarReadout(c, &cache, l, nil, pos, 1, float32(size[0]), float32(size[1]), "clear", "", "editorial", "", taskbarLyricArtwork{}, true)
			}, size[0], size[1], ui.TesterOptions{Dark: true, Now: time.Unix(700, 0)})
			w, h := cache.dissolve.layout.Size()
			if w > float32(size[0]-26)+.01 || h > float32(size[1]-3)+.01 || !strings.Contains(cache.dissolve.text, strings.TrimSpace(last.Text)) {
				t.Fatalf("%q %v clipped actual final phrase: %.2f x %.2f, %q", txt, size, w, h, cache.dissolve.text)
			}
			im := v.Image()
			n := 0
			for i := 3; i < len(im.Pix); i += 4 {
				// Tiny fitted type can be entirely antialiased (no fully
				// saturated pixel), but its active ink exceeds half coverage.
				if im.Pix[i] > 127 {
					n++
				}
			}
			if n < 10 {
				t.Fatalf("no visible final word %q %v: %d ink pixels", txt, size, n)
			}
			saveTestFrame(t, v, fmt.Sprintf("dissolve-last-word-%dx%d.png", size[0], size[1]))
		}
	}
}

// Under the old baseline-snap path different fractional vertical positions
// of one retained glyph could draw the exact same pixels. The compositor
// motion path interpolates between each quarter pixel without re-shaping.
func TestTaskbarDissolveFractionalMotion(t *testing.T) {
	l := dissolveSmoothFixture("Amber")
	var cache taskbarPhraseCache
	at := l.At + 200*time.Millisecond
	var ptime float32
	v := ui.NewTesterWith(func(c *ui.Context) {
		c.Root().Background(ui.Transparent).Clip()
		cache.prepare(c, l, at, 360, 36, "", "")
		d := cache.dissolve.prepare(&cache, l, 360, 36)
		ui.Box(c).Size(360, 36).Draw(func(p *ui.Painter, r ui.Rect) {
			p.TextLayoutRepaintMotion(d.layout, 0, 0, white, func(i int) (ui.Color, ui.TextShadow, ui.Point) { return white, ui.TextShadow{}, ui.Point{Y: ptime} })
		})
	}, 360, 36, ui.TesterOptions{Dark: true, Now: time.Unix(700, 0)})
	prior := bytes.Clone(v.Image().Pix)
	layout := cache.dissolve.layout
	for _, y := range []float32{.25, .5, .75, 1} {
		ptime = y
		v.Frame()
		im := v.Image().Pix
		if bytes.Equal(prior, im) || cache.dissolve.layout != layout {
			t.Fatalf("motion %g did not move the same glyph by a fractional pixel", y)
		}
		copy(prior, im)
	}
}
