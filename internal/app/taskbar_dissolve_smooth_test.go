package app

import (
	"bytes"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Settled words used to leave a black outline under the fading foreground
// or a bright second silhouette. Compare every premultiplied RGBA channel to
// an independent single-pass native reference at the correct authored opacity.
// The real Windows overlay has a transparent root (grayscale antialiasing);
// an opaque control instead selects ClearType and allows different native
// joined masks when every word is painted the same color. Neither is a halo.
func TestTaskbarDissolveSingleInkRaster(t *testing.T) {
	for lang, text := range map[string]string{"en": "Amber cedar stone", "ar": "نور زَهْرة هادئ", "mixed": "نور Amber هادئ"} {
		for _, bg := range []string{"clear", ""} {
			t.Run(lang+"/"+bg, func(t *testing.T) {
				l := dissolveSmoothFixture(text)
				// Neutral midpoint of the full-line drift; explicit timing:
				// completed first word, settled middle word, upcoming last.
				windows := [3][2]time.Duration{{0, 2 * time.Second}, {2 * time.Second, 5 * time.Second}, {5 * time.Second, 7 * time.Second}}
				for i := range l.Words {
					l.Words[i].Start = l.At + windows[i][0]
					l.Words[i].End = l.At + windows[i][1]
				}
				at := l.At + 4*time.Second
				var cache taskbarPhraseCache
				v := ui.NewTesterWith(func(c *ui.Context) {
					c.Root().Background(ui.Transparent).Clip()
					drawTaskbarReadout(c, &cache, l, nil, at, 1, 360, 36, bg, "", "", "", taskbarLyricArtwork{}, true)
				}, 360, 36, ui.TesterOptions{Dark: true, Now: time.Unix(700, 0)})
				actual := bytes.Clone(v.Image().Pix)
				d := &cache.dissolve
				shapes := slices.Clone(d.shapes)
				for i := range shapes {
					shapes[i].Stroke = ui.TextStroke{}
					shapes[i].Shadow = ui.TextShadow{}
					shapes[i].Color = white
				}
				mask := ui.ShapeRichTextWith(shapes, ui.Font{Family: cache.font.fontForText(l.Text), Size: cache.size, Weight: cache.font.weight}, ui.TextShape{Width: 334, Align: ui.Center, Direction: lyricDirection(l.Text), NoBreakWords: true})
				withInk := false
				ref := ui.NewTesterWith(func(c *ui.Context) {
					c.Root().Background(ui.Transparent).Clip()
					ui.Column(c).Size(360, 36).Justify(ui.Center).AlignItems(ui.Center).Clip().Padding(1, 7).Children(func() {
						box := ui.Box(c).Size(346, min(float32(33), d.height))
						if bg == "" {
							box.Background(ui.Hex("#101014").Alpha(.8)).Radius(5)
						}
						box.Draw(func(p *ui.Painter, r ui.Rect) {
							if withInk {
								p.TextLayoutRepaint(mask, r.X+6, r.Y+(r.H-d.height)/2, white, func(i int) (ui.Color, ui.TextShadow, ui.Point) {
									ink := float32(.44)
									switch cache.pieces[d.piece[i]].state {
									case 1:
										ink = .56
									case 2:
										ink = 1
									}
									return white.Alpha(ink), ui.TextShadow{}, ui.Point{}
								})
							}
						})
					})
				}, 360, 36, ui.TesterOptions{Dark: true, Now: time.Unix(700, 0)})
				plate := bytes.Clone(ref.Image().Pix)
				withInk = true
				ref.Frame()
				expected := ref.Image().Pix
				lit, dim := 0, 0
				for i := 0; i < len(actual); i += 4 {
					for ch := 0; ch < 4; ch++ {
						if actual[i+ch] != expected[i+ch] {
							t.Fatalf("not single glyph ink at (%d,%d), channel %d: got %d want %d", (i/4)%360, (i/4)/360, ch, actual[i+ch], expected[i+ch])
						}
					}
					if actual[i] > 220 && actual[i] > plate[i]+5 {
						lit++
					}
					if actual[i] > 85 && actual[i] < 135 && actual[i] > plate[i]+5 {
						dim++
					}
				}
				if lit < 3 || dim < 3 {
					t.Fatalf("missing bright current or dim neighbor: %d / %d pixels", lit, dim)
				}
				saveTestFrame(t, v, fmt.Sprintf("single-ink-%s-%s.png", lang, bg))
			})
		}
	}
}

// During the desktop-style entrance the actual native-painter entry point
// used to rebuild on a 30 Hz timer. Count the playback samples from retained
// repaints on 60/120/180 Hz; a settled, paused or reduced strip must go idle.
func TestTaskbarDissolveRetainedRefresh(t *testing.T) {
	for _, hz := range []int{60, 120, 180} {
		t.Run(fmt.Sprintf("%dHz", hz), func(t *testing.T) {
			l := dissolveSmoothFixture("مصباح Amber هادئ")
			pos := l.At + 10*time.Millisecond
			var cache taskbarPhraseCache
			builds, paints := 0, 0
			playing := true
			v := ui.NewTesterWith(func(c *ui.Context) {
				builds++
				c.Root().Background(ui.Hex("#434957"))
				drawTaskbarReadoutClock(c, &cache, l, nil, pos, 1, 360, 36, "clear", "", "", "", taskbarLyricArtwork{}, playing, 1, func() time.Duration { paints++; return pos })
			}, 360, 36, ui.TesterOptions{Dark: true, RefreshHz: float32(hz), Now: time.Unix(700, 0)})
			b0, p0 := builds, paints
			distinct := 0
			prev := bytes.Clone(v.Image().Pix)
			layout := cache.dissolve.layout
			step := time.Second/time.Duration(hz) + time.Nanosecond
			for i := 0; i < hz/3; i++ {
				pos += step
				v.Advance(step)
				current := v.Image().Pix
				if !bytes.Equal(prev, current) {
					distinct++
					copy(prev, current)
				}
			}
			if builds != b0 || paints-p0 < hz/3-2 || paints-p0 > hz/3+2 || distinct < 8 || cache.dissolve.layout != layout {
				t.Fatalf("active: %d rebuilds, %d sampled paints, %d distinct images", builds-b0, paints-p0, distinct)
			}
			pos = l.At + 1750*time.Millisecond
			v.Advance(2 * step)
			p0 = paints
			for range hz / 5 {
				pos += step
				v.Advance(step)
			}
			if paints-p0 < hz/5-2 || builds != b0 {
				t.Fatal("continuous motion stopped during a held real cue")
			}
			pos = l.End + 1500*time.Millisecond
			v.Advance(2 * step)
			p0 = paints
			v.Advance(200 * time.Millisecond)
			if paints != p0 || v.FramePending() {
				t.Fatal("completed lyric readout kept redrawing")
			}
			playing = false
			pos = l.At + 70*time.Millisecond
			v.Frame()
			v.Advance(step)
			p0 = paints
			b0 = builds
			paused := bytes.Clone(v.Image().Pix)
			v.Advance(500 * time.Millisecond)
			if paints != p0 || builds != b0 || v.FramePending() || !bytes.Equal(paused, v.Image().Pix) {
				t.Fatal("paused strip kept animating")
			}
			playing = true
			v.SetPreferences(ui.Preferences{ReduceMotion: true})
			v.Frame()
			v.Advance(step)
			p0 = paints
			b0 = builds
			v.Advance(500 * time.Millisecond)
			if paints != p0 || builds != b0 || v.FramePending() {
				t.Fatal("reduced motion strip kept animating")
			}
		})
	}
}
