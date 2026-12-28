package app

import (
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/lyrics"
)

// Reuse the desktop's actual stagger/envelopes and its carousel's retained
// glyph technique. Only the rise, drift and soft focus are reduced to fit
// the small taskbar lane. No fullscreen blur layer or per-frame reshaping.
type taskbarDissolveLayout struct {
	source, shapes []ui.Span
	piece          []int
	layout         *ui.TextLayout
	text           string
	width, height  float32
	clear          bool
}

func (d *taskbarDissolveLayout) prepare(c *taskbarPhraseCache, line lyrics.Line, width float32, clear bool) *taskbarDissolveLayout {
	if d.layout != nil && d.width == width && d.clear == clear && slices.EqualFunc(d.source, c.spans, func(a, b ui.Span) bool {
		return a.Text == b.Text && a.Size == b.Size && a.Font == b.Font && a.Weight == b.Weight && a.LetterSpacing == b.LetterSpacing
	}) {
		return d
	}
	d.width, d.clear = width, clear
	d.source = append(d.source[:0], c.spans...)
	d.shapes, d.piece = d.shapes[:0], d.piece[:0]
	var text strings.Builder
	for i, span := range c.spans {
		text.WriteString(span.Text)
		// Unsplittable words, including Arabic joining clusters, keep the
		// same shape. Only line-timed text is split at spaces for the
		// decorative stagger, and every piece shares the real line cue.
		parts := []string{span.Text}
		if !c.timed {
			parts = strings.SplitAfter(span.Text, " ")
		}
		for _, part := range parts {
			if part == "" {
				continue
			}
			span.Text = part
			span.Color = white
			span.Background = ui.Transparent
			if clear {
				span.Stroke = ui.NewTextStroke(.6, ui.Hex("#000000"))
			}
			// Decorations on a Signal cue must not persist to later words.
			// Signal's separate rail remains visible during the dissolve.
			span.Underline, span.DottedUnderline = false, false
			d.shapes = append(d.shapes, span)
			d.piece = append(d.piece, i)
		}
	}
	d.text = text.String()
	d.layout = ui.ShapeRichTextWith(d.shapes, ui.Font{Family: c.font.fontForText(line.Text), Size: c.size, Weight: c.font.weight}, ui.TextShape{Width: max(1, width-26), Align: ui.Center, Direction: lyricDirection(line.Text), NoBreakWords: true})
	_, d.height = d.layout.Size()
	return d
}

func taskbarDeskFade(cache *taskbarPhraseCache, l lyrics.Line, next *lyrics.Line, pos, cue time.Duration) deskFade {
	f := deskFade{pos: pos, at: cue, enters: true}
	// The desktop dissolves only when a real replacement line is due.
	// Keep the final line stable; a long instrumental interval is handled
	// by the overlay's shared gap display rather than a guessed vocal cue.
	if next != nil && next.At > cue && !next.RestOnly && next.At-l.End <= 4*time.Second {
		f.change = next.At
	}
	if len(cache.pages) > 1 && cache.bucket >= 0 {
		f.change = 0 // page turnover is a readout, not a sung-word cue
	}
	return f
}

// Ink is neutral white, with a fast-rise/slow-decay glow. The attack and
// release use the desktop curves and are keyed to the authored interval,
// including separate syllables of one joined word.
func taskbarWordFade(w lyrics.Word, pos time.Duration) (light, glow float32) {
	dur := w.End - w.Start
	if dur <= 0 || pos < w.Start {
		return .44, 0
	}
	attack := min(100*time.Millisecond, max(20*time.Millisecond, dur/4))
	release := min(220*time.Millisecond, max(60*time.Millisecond, dur/2))
	in := deskIn(clamp01(float32(pos-w.Start) / float32(attack)))
	out := deskOut(clamp01(float32(pos-w.End) / float32(release)))
	base := float32(.44 + .12*clamp01(float32(pos-w.Start)/float32(dur)))
	glow = in * (1 - out)
	return base + (1-base)*glow, glow
}

func taskbarPieceInk(p taskbarWordPiece, l lyrics.Line, pos time.Duration, timed bool) (light, glow float32, sung time.Duration) {
	if !timed {
		return 1, 0, 0 // purely decorative stagger; no per-word clock
	}
	if p.first < 0 || p.last >= len(l.Words) {
		return .44, 0, 0
	}
	light = .44
	for i := p.first; i <= p.last; i++ {
		w := l.Words[i]
		v, g := taskbarWordFade(w, pos)
		light, glow = max(light, v), max(glow, g)
		sung = max(sung, w.End)
	}
	return
}

func (d *taskbarDissolveLayout) paint(p *ui.Painter, r ui.Rect, f deskFade, pieces []taskbarWordPiece, l lyrics.Line, alpha float32, timed bool, nudge float32) {
	f.n = len(d.shapes)
	rt := float32(1)
	if lyricDirection(l.Text) == ui.RightToLeft {
		rt = -1
	}
	y := r.Y + (r.H-d.height)/2 + nudge
	// At small sizes there is very little room for vertical motion. Scale
	// the desktop's rise/drift down and keep the baseline clear of the clip.
	amp := min(float32(1), r.H/38)
	p.TextLayoutRepaintScaled(d.layout, r.X+6, y, white, func(i int) (ui.Color, ui.TextShadow, ui.Point, float32) {
		word := pieces[d.piece[i]]
		ink, glow, sung := taskbarPieceInk(word, l, f.pos, timed)
		in, out := f.easedWord(i, sung)
		// Keep a readable floor for a word that is already being sung;
		// decorative entrance never suppresses actual synchronization.
		floor := float32(.20)
		if word.state == 2 {
			floor = .80
		}
		if !timed {
			floor = .55
		}
		in = max(floor, in)
		k := alpha * in * (1 - out)
		spread := (float32(i)+.5)/float32(max(1, f.n)) - .5
		// Use a small glyph shadow instead of allocating a blurred layer.
		// A neutral rim fades into focus and out like the desktop smoke.
		blur := .8 + 2.6*(1-in) + 2.5*out + 1.8*glow
		shadow := ui.NewTextShadow(0, 0, blur, white.Alpha(k*(.24*glow+.17*max(1-in, out))))
		if glow == 0 && in == 1 && out == 0 {
			shadow = ui.NewTextShadow(0, 1, 1, ui.Hex("#000000").Alpha(.85*alpha))
		}
		return white.Alpha(ink * k), shadow, ui.Point{X: rt * spread * 7 * out * amp, Y: (3.5*(1-in) - 4.5*out) * amp}, 1
	})
}

func taskbarDissolveWait(f deskFade, pieces []taskbarWordPiece, l lyrics.Line, timed bool) time.Duration {
	var wait time.Duration
	// Schedule only where a visible, time-varying envelope is active. The
	// remaining line/word boundaries are handled by the existing clock.
	window := func(start, end time.Duration) {
		if end <= f.pos || end <= start {
			return
		}
		w := start - f.pos
		if w <= 0 {
			w = min(taskbarCueTick, end-f.pos)
		}
		if wait == 0 || w < wait {
			wait = w
		}
	}
	step := min(70*time.Millisecond, deskInSpan/time.Duration(max(1, f.n)))
	window(f.at, f.at+deskInTime+time.Duration(max(0, f.n-1))*step)
	if f.change > 0 {
		window(f.change-deskOutFrom, f.change)
	}
	if timed {
		for _, piece := range pieces {
			if piece.first < 0 || piece.last >= len(l.Words) {
				continue
			}
			for i := piece.first; i <= piece.last; i++ {
				w := l.Words[i]
				// Keep the cadence bounded to attack/release, not the long steady word.
				// During the brief authored attack/release, the glow and ink vary.
				dur := w.End - w.Start
				attack := min(100*time.Millisecond, max(20*time.Millisecond, dur/4))
				release := min(220*time.Millisecond, max(60*time.Millisecond, dur/2))
				window(w.Start, w.Start+attack)
				window(w.End, w.End+release)
			}
		}
	}
	return wait
}
