package app

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"strings"
	"testing"
	"time"
	"vinyl/internal/lyrics"
)

func TestTaskbarReadableReview(t *testing.T) {
	for lang, text := range map[string]string{"en": "A copper lantern glows beside the window at midnight", "ar": "يضيء مصباح نحاسي قرب النافذة في المساء الهادئ"} {
		line := lyrics.Line{Text: text, At: time.Second, End: 7 * time.Second, Timed: true}
		line.Words = lyrics.SpreadWords(text, line.At, line.End)
		for _, dim := range [][2]int{{180, 24}, {360, 42}, {42, 360}} {
			w, h := dim[0], dim[1]
			tt := ui.NewTester(func(c *ui.Context) {
				c.Root().Background(ui.Hex("#282938")).Center()
				box := ui.Box(c).Absolute().Center()
				lo, sh := w, h
				if h > w {
					lo, sh = h, w
					box.Size(float32(h), float32(w)).Left(float32(w-h) / 2).Top(float32(h-w) / 2).Rotate(-90)
				} else {
					box.Size(float32(w), float32(h)).Left(0).Top(0)
				}
				box.Children(func() {
					drawTaskbarLyric(c, line, 4500*time.Millisecond, 1, float32(lo), float32(sh), "frost", "", "editorial", taskbarLyricArtwork{})
				})
			}, w, h)
			tt.Frame()
			saveTestFrame(t, tt, fmt.Sprintf("strip-%s-%dx%d.png", lang, w, h))
		}
	}
}

// Long line-only cues must reveal every real word, including the final one.
// Their pages are timing a readout, not manufacturing per-word synchronization.
func TestTaskbarUntimedPagesAndReducedMotion(t *testing.T) {
	for _, txt := range []string{"Copper lanterns near the white window at midnight", "مصباح صغير يضيء النافذة عند آخر المساء", "湖の向こうに青い灯りが見える静かな夕暮れ"} {
		l := lyrics.Line{Text: txt, At: time.Second, End: 12 * time.Second}
		cache := taskbarPhraseCache{}
		at := l.At
		var wait time.Duration
		tt := ui.NewTester(func(c *ui.Context) {
			wait = drawTaskbarCue(c, &cache, l, at, 1, 160, 40, "frost", "", "inter", "glide", taskbarLyricArtwork{}, true)
		}, 160, 40)
		tt.SetPreferences(ui.Preferences{ReduceMotion: true})
		tt.Frame()
		if len(cache.pages) < 2 || wait <= taskbarCueDuration("glide") {
			t.Fatalf("did not paginate long line: %v %v", cache.pages, wait)
		}
		if strings.Join(strings.Fields(strings.Join(cache.pages, "")), "") != strings.Join(strings.Fields(txt), "") {
			t.Fatalf("altered original text: %q, pages %q", txt, cache.pages)
		}
		for i := 1; i < len(cache.pages); i++ {
			if wait <= 0 {
				t.Fatal("no next page")
			}
			at += wait
			tt.Frame()
			if cache.spans[0].Text != cache.pages[i] || cache.spans[0].Background.A != 0 {
				t.Fatalf("page %d: %+v", i, cache.spans)
			}
		}
		if wait != 0 {
			t.Fatal("wake after last static page")
		}
	}
}

// Transition frames are bounded, stand still when paused/reduced, reverse the
// glide for RTL, and don't introduce a blank frame on consecutive fast lines.
func TestTaskbarMotionBoundaries(t *testing.T) {
	for _, motion := range taskbarLyricMotions {
		count := 0
		var elapsed time.Duration
		for elapsed < time.Second {
			p := taskbarCueAt(motion.id, elapsed, false, false)
			if p.wait == 0 {
				break
			}
			if p.wait <= 0 {
				t.Fatal("nonpositive delay")
			}
			elapsed += p.wait
			count++
		}
		if count > 25 || motion.id != "still" && (count < 12 || elapsed < 500*time.Millisecond) || motion.id == "still" && count != 0 {
			t.Fatalf("%s scheduled %d poses", motion.id, count)
		}
		p := taskbarCueAt(motion.id, 20*time.Millisecond, true, true)
		if p.wait != 0 || p.x != 0 || p.y != 0 || p.rail != 0 || p.scale != 1 {
			t.Fatal("reduced motion was not static")
		}
	}
	if taskbarCueAt("glide", 50*time.Millisecond, true, false).x != -taskbarCueAt("glide", 50*time.Millisecond, false, false).x {
		t.Fatal("wrong reading direction")
	}
	for _, at := range []time.Duration{time.Second, 1050 * time.Millisecond, 1100 * time.Millisecond} {
		f := taskbarLyricAt([]lyrics.Line{{Text: "One", At: time.Second, End: 1100 * time.Millisecond}, {Text: "Two", At: 1100 * time.Millisecond, End: 1220 * time.Millisecond}}, at)
		if f.text == "" || f.alpha != 1 {
			t.Fatalf("blank at real lyric boundary %v", at)
		}
	}
}

// A provider that splits an Arabic word into syllables must not break its joins.
func TestTaskbarJoinedCueFallback(t *testing.T) {
	l := lyrics.Line{At: time.Second, End: 3 * time.Second, Text: "نور المساء", Timed: true, Words: []lyrics.Word{{Text: "ن", Start: time.Second, End: 2 * time.Second}, {Text: "ور", Start: 2 * time.Second, End: 3 * time.Second}}}
	p, i := taskbarWordPieces(l, 1500*time.Millisecond)
	if i != 0 || len(p) != 2 || p[0].text != "نور" || p[0].state != 2 || p[1].state != 0 {
		t.Fatalf("broke original Arabic into %+v", p)
	}
}

// Four real renderer snapshots and seven font specimens allow inspection with
// the same native rich-text shaping path as the click-through Windows strip.
func TestTaskbarMotionSpecimens(t *testing.T) {
	l := lyrics.Line{Text: "Copper lantern", At: time.Second, End: 4 * time.Second, Timed: true}
	l.Words = lyrics.SpreadWords(l.Text, l.At, l.End)
	var mode, font string
	var cache taskbarPhraseCache
	tt := ui.NewTester(func(c *ui.Context) {
		c.Root().Background(ui.Hex("#22242C")).Center()
		drawTaskbarCue(c, &cache, l, 1060*time.Millisecond, 1, 300, 42, "frost", "", font, mode, taskbarLyricArtwork{}, true)
	}, 300, 42)
	frames := map[string]bool{}
	for _, o := range taskbarLyricMotions {
		mode = o.id
		tt.Frame()
		k := string(tt.Image().Pix)
		if frames[k] {
			t.Fatal("identical strip pixels for " + mode)
		}
		frames[k] = true
		saveTestFrame(t, tt, fmt.Sprintf("motion-%s.png", mode))
	}
	frames = map[string]bool{}
	mode = "still"
	for _, o := range taskbarLyricFonts {
		font = o.id
		tt.Frame()
		k := string(tt.Image().Pix)
		if frames[k] {
			t.Fatal("indistinct font pixels for " + font)
		}
		frames[k] = true
		saveTestFrame(t, tt, fmt.Sprintf("font-%s.png", font))
	}
}

func BenchmarkTaskbarWarmedActivePhrase(b *testing.B) {
	line := lyrics.Line{Text: "A copper lantern glows beside the window at midnight", At: time.Second, End: 7 * time.Second, Timed: true}
	line.Words = lyrics.SpreadWords(line.Text, line.At, line.End)
	var cache taskbarPhraseCache
	var measured bool
	tt := ui.NewTester(func(c *ui.Context) {
		if measured {
			return
		}
		measured = true
		cache.prepare(c, line, 4500*time.Millisecond, 360, 42, "", "inter")
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			cache.prepare(c, line, 4500*time.Millisecond, 360, 42, "", "inter")
		}
		b.StopTimer()
	}, 360, 42)
	tt.Frame()
}

// A real family, not a weight of the inherited sans. Latin and Arabic examples
// use the actual small-strip renderer and its accessibility overrides.
func TestTaskbarDistinctDisplayFamilies(t *testing.T) {
	families := map[string]string{"condensed": "Oswald", "rounded": "Nunito", "hand": "Caveat", "slab": "Arvo", "graffiti": "Sedgwick Ave Display"}
	for lang, txt := range map[string]string{"en": "Copper lantern", "ar": "مصباح نحاسي"} {
		l := lyrics.Line{Text: txt, At: time.Second, End: 4 * time.Second, Timed: true}
		l.Words = lyrics.SpreadWords(txt, l.At, l.End)
		for _, opts := range taskbarLyricFonts[:taskbarLegacyFontsAt] {
			for _, dim := range [][2]int{{180, 24}, {300, 42}} {
				var face taskbarLyricTypeface
				tt := ui.NewTester(func(c *ui.Context) {
					c.Root().Background(ui.Hex("#22242C")).Center()
					face = taskbarLyricsTypeface(c, opts.id, txt, float32(dim[1]))
					drawTaskbarLyric(c, l, 1060*time.Millisecond, 1, float32(dim[0]), float32(dim[1]), "frost", "", opts.id, taskbarLyricArtwork{})
				}, dim[0], dim[1])
				tt.Frame()
				if fam, ok := families[opts.id]; ok {
					decorative := opts.id == "graffiti" || opts.id == "hand"
					wantFace := !decorative || dim[1] >= 25
					if strings.HasPrefix(face.family, fam+",") != wantFace {
						t.Fatalf("%s/%v not resolved: %+v", opts.id, dim, face)
					}
					if wantFace && lang == "ar" && decorative && !strings.Contains(face.family, "Aref Ruqaa") {
						t.Fatalf("%s missing Arabic script face", opts.id)
					}
					if dim[1] >= 25 && decorative {
						if !tt.HasText(strings.Fields(txt)[0]) {
							t.Fatal("missing active word")
						}
						tt.SetPreferences(ui.Preferences{HighContrast: true})
						tt.Frame()
						if strings.HasPrefix(face.family, fam+",") {
							t.Fatal("high contrast failed to switch decorative face")
						}
						tt.SetPreferences(ui.Preferences{})
						tt.Frame()
					}
				}
				if !tt.HasText(strings.Fields(txt)[0]) {
					t.Fatal("current word hidden: " + opts.id)
				}
				if opts.id == "graffiti" && lang == "en" && dim[1] == 42 {
					im := tt.Image()
					for _, y := range []int{0, 1, dim[1] - 2, dim[1] - 1} {
						for x := 15; x < dim[0]-15; x++ {
							r, g, b, _ := im.At(x, y).RGBA()
							if r > 0xd800 && g > 0xd800 && b > 0xd800 {
								t.Fatalf("graffiti ink clips taskbar edge at %d,%d", x, y)
							}
						}
					}
				}
				saveTestFrame(t, tt, fmt.Sprintf("display-%s-%s-%dx%d.png", opts.id, lang, dim[0], dim[1]))
			}
		}
	}
}
