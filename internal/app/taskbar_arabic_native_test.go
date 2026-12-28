package app

import (
	"crypto/sha256"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/lyrics"
)

// Native DirectWrite applies only a span's first family. Assert the real
// measured and painted word uses that first face, not a Linux-only fallback.
func TestTaskbarArabicPrimaryAndPixels(t *testing.T) {
	for _, text := range []string{"هَذا سَطرٌ لِتَجرِبة الخَطّ", "Beat هَذا سَطرٌ 24", "Night drive"} {
		for _, timed := range []bool{false, true} {
			for _, width := range []int{180, 400} {
				line := lyrics.Line{Text: text, At: 0, End: 4 * time.Second, Timed: timed}
				if timed {
					line.Words = lyrics.SpreadWords(text, line.At, line.End)
				}
				// Focus now deliberately isolates a single timed word. Select
				// a genuinely Arabic cue when comparing Arabic glyph pixels.
				at := 900 * time.Millisecond
				for _, w := range line.Words {
					if containsArabicTaskbar(w.Text) {
						at = w.Start + (w.End-w.Start)/2
						break
					}
				}
				var cache taskbarPhraseCache
				v := ui.NewTesterWith(func(c *ui.Context) {
					c.Root().Background(ui.Hex("#182031"))
					drawTaskbarCue(c, &cache, line, at, 1, float32(width), 32, "velvet", "focus", "slab", "still", taskbarLyricArtwork{}, false)
				}, width, 32, ui.TesterOptions{Dark: true, Preferences: ui.Preferences{ReduceMotion: true}})
				got := map[[32]byte]string{}
				for _, opt := range arabicLyricFaces[1:] {
					cache.setArabicFont(opt.id)
					v.Advance(time.Second)
					v.Frame()
					var explicit int
					for _, span := range cache.spans {
						if containsArabicTaskbar(span.Text) {
							mixed := false
							for _, r := range span.Text {
								if r < 128 && (r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z') {
									mixed = true
								}
							}
							if !mixed {
								if !strings.HasPrefix(span.Font, registeredArabicLyricFace(opt.id)+",") {
									t.Fatalf("%s is not first in span %q: %s", opt.id, span.Text, span.Font)
								}
								explicit++
							}
						}
					}
					digest := sha256.Sum256(v.Image().Pix)
					if containsArabicTaskbar(text) {
						if prior, ok := got[digest]; ok {
							t.Fatalf("identical taskbar frame %s/%s text=%q timed=%v width=%d explicit=%d", prior, opt.id, text, timed, width, explicit)
						}
					} else if len(got) > 0 {
						if _, ok := got[digest]; !ok {
							t.Fatalf("English-only pixels changed for %s", opt.id)
						}
					}
					got[digest] = opt.id
				}
			}
		}
	}
}
