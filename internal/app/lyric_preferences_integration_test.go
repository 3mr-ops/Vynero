package app

import (
	"github.com/egoist/mygo/ui"
	"strings"
	"testing"
	"time"
	"vinyl/internal/lyrics"
)

// The strip must preserve both independent preferences when the phrase cache is rebuilt.
func TestArabicFaceAndSizeShareTimedStrip(t *testing.T) {
	line := lyrics.Line{Text: "ضوء القمر يعود", At: 0, End: 6 * time.Second, Timed: true}
	line.Words = lyrics.SpreadWords(line.Text, line.At, line.End)
	var m taskbarPhraseCache
	face, size, pos := "ruqaa", "small", line.Words[0].Start+time.Millisecond
	view := ui.NewTesterWith(func(c *ui.Context) {
		c.Root().Background(ui.Hex("#202838"))
		m.setArabicFont(face)
		m.setSizeMode(size)
		drawTaskbarCue(c, &m, line, pos, 1, 440, 48, "frost", "", "slab", "still", taskbarLyricArtwork{}, false)
	}, 440, 48, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	check := func(wantWord string) {
		t.Helper()
		view.Frame()
		if !strings.Contains(m.font.family, registeredArabicLyricFace(face)) || m.arabicID != face || m.sizeMode != size {
			t.Fatalf("strip lost face/size: %q, %q, %q", m.font.family, m.arabicID, m.sizeMode)
		}
		var n int
		for _, span := range m.spans {
			if span.Background.A != 0 {
				n++
				if strings.TrimSpace(span.Text) != strings.TrimSpace(wantWord) || !span.Underline {
					t.Fatalf("bad current marker %q, want %q", span.Text, wantWord)
				}
			}
		}
		if n != 1 {
			t.Fatalf("expected exactly one active word, got %d", n)
		}
	}
	check(line.Words[0].Text)
	small := m.size
	size = "large"
	check(line.Words[0].Text)
	if m.size <= small {
		t.Fatalf("larger option did not enlarge the selected Arabic face: %f -> %f", small, m.size)
	}
	face = "kufi"
	pos = line.Words[1].Start + time.Millisecond
	check(line.Words[1].Text)
}
