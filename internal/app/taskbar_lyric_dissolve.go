package app

import (
	"math"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/lyrics"
)

// Reuse the desktop's actual stagger/envelopes and its carousel's retained
// glyph technique. Only the rise and drift are reduced to fit
// the small taskbar lane. No fullscreen blur layer or per-frame reshaping.
type taskbarDissolveLayout struct {
	source, shapes                 []ui.Span
	piece                          []int
	layout                         *ui.TextLayout
	text                           string
	width, height, short, inkWidth float32
}

func (d *taskbarDissolveLayout) prepare(c *taskbarPhraseCache, line lyrics.Line, width, short float32) *taskbarDissolveLayout {
	if d.layout != nil && d.width == width && d.short == short && slices.EqualFunc(d.source, c.spans, func(a, b ui.Span) bool {
		return a.Text == b.Text && a.Size == b.Size && a.Font == b.Font && a.Weight == b.Weight && a.LetterSpacing == b.LetterSpacing
	}) {
		return d
	}
	d.width, d.short = width, short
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
			// A dimming foreground over an opaque black stroke leaves a hollow
			// outline on the transparent Windows strip. Use the same single
			// coverage mask for every frame, including fully settled words.
			span.Stroke, span.Shadow = ui.TextStroke{}, ui.TextShadow{}
			// Decorations on a Signal cue must not persist to later words.
			// Signal's separate rail remains visible during the dissolve.
			span.Underline, span.DottedUnderline = false, false
			d.shapes = append(d.shapes, span)
			d.piece = append(d.piece, i)
		}
	}
	d.text = text.String()
	font := ui.Font{Family: c.font.fontForText(line.Text), Size: c.size, Weight: c.font.weight}
	shape := ui.TextShape{Align: ui.Center, Direction: lyricDirection(line.Text), NoBreakWords: true}
	// Measure the actual retained shaper before imposing a wrap width:
	// native fallback/RTL metrics need not equal the earlier measurement.
	// Keep the full selected phrase on one row, leaving room for its motion.
	natural := ui.ShapeRichTextWith(d.shapes, font, shape)
	w, h := natural.Size()
	fit := min(float32(1), max(1, width-30)/max(1, w), max(1, short-3)/max(1, h))
	if fit < 1 {
		font.Size *= fit
		for i := range d.shapes {
			d.shapes[i].Size *= fit
			d.shapes[i].LetterSpacing *= fit
		}
	}
	shape.Width = max(1, width-26)
	d.layout = ui.ShapeRichTextWith(d.shapes, font, shape)
	d.inkWidth, d.height = d.layout.Size()

	return d
}

// Keep any authored held final word, even if a provider's line-level
// End was earlier than its last available word timestamp.
func taskbarAuthoredEnd(l lyrics.Line) time.Duration {
	end := max(l.At, l.End)
	if l.Timed {
		for _, w := range l.Words {
			end = max(end, w.End)
		}
	}
	return end
}

func taskbarDeskFade(cache *taskbarPhraseCache, l lyrics.Line, next *lyrics.Line, pos, cue time.Duration) deskFade {
	f := deskFade{pos: pos, at: cue, enters: true}
	// Finish the fade at the actual replacement or at the existing end
	// of the readout during a long break. Never cut off a still-sung word.
	end := taskbarAuthoredEnd(l)
	if next != nil && next.At > cue && next.At-end <= 4*time.Second {
		f.change = next.At
	} else if end > cue {
		f.change = end + time.Second
	}
	if n := len(cache.pages); n > 1 && cache.bucket >= 0 && cache.bucket < n-1 {
		// A line-only page is a decorative readout, not word timing. Fade
		// that page to the existing next-page boundary; the last page
		// must keep its real replacement/outro tail.
		f.change = cue + (l.End-l.At)/time.Duration(n)
	}
	return f
}

// Ink is neutral white, with a fast attack and a soft release. The attack and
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

// A timed line's authored interval or consecutive real line timestamps
// determine the motion. Pages are display-only subdivisions of a line-only
// source; they do not manufacture synchronized word cues.
func taskbarFlowEnd(c *taskbarPhraseCache, l lyrics.Line, next *lyrics.Line, cue time.Duration) time.Duration {
	if n := len(c.pages); n > 1 && c.bucket < n-1 {
		return cue + (l.End-l.At)/time.Duration(n)
	}
	end := taskbarAuthoredEnd(l)
	if next != nil && next.At > cue && (next.At < end || !next.RestOnly && (end <= cue || !c.timed && next.At-end <= 4*time.Second)) {
		return next.At
	}
	return end
}

func taskbarFlowProgress(pos, from, end time.Duration) float32 {
	if end <= from {
		return .5
	}
	return clamp01(float32(pos-from) / float32(end-from))
}

func taskbarPulseProgress(piece taskbarWordPiece, l lyrics.Line, pos time.Duration, timed bool, linePhase float32) float32 {
	// Line-only sources breathe as a whole; real word cues can pulse
	// throughout their authored duration, but gaps never become sung words.
	sine := func(x float32) float32 { return float32(math.Sin(float64(x) * math.Pi)) }
	if !timed {
		return sine(linePhase)
	}
	for i := piece.first; i >= 0 && i <= piece.last && i < len(l.Words); i++ {
		w := l.Words[i]
		if pos >= w.Start && pos < w.End {
			return sine(taskbarFlowProgress(pos, w.Start, w.End))
		}
	}
	return .22 * sine(linePhase)
}

func (d *taskbarDissolveLayout) paint(p *ui.Painter, r ui.Rect, f deskFade, pieces []taskbarWordPiece, l lyrics.Line, alpha float32, timed bool, nudge float32, mode string, end time.Duration) {
	f.n = len(d.shapes)
	rt := float32(1)
	if lyricDirection(l.Text) == ui.RightToLeft {
		rt = -1
	}
	y := r.Y + (r.H-d.height)/2 + nudge
	// Motion is small enough to stay within the physical strip. It still
	// moves between pixel centers, and across the actual entire line.
	amp := min(float32(1), max(0, (d.short-d.height-2)/11))
	phase := taskbarFlowProgress(f.pos, f.at, end)
	flow := 2*phase - 1
	p.TextLayoutRepaintAnimated(d.layout, r.X+6, y, white, func(i int) (ui.Color, ui.TextShadow, ui.Point, float32) {
		word := pieces[d.piece[i]]
		ink, _, sung := taskbarPieceInk(word, l, f.pos, timed)
		fade := f
		index := i
		if mode == "lift" || mode == "glide" || mode == "pulse" {
			fade.n, index = 1, 0 // whole-strip entrance/release for these styles
		}
		in, out := taskbarDissolveWord(fade, index, sung)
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
		scale := float32(1)
		var drift ui.Point
		switch mode {
		case "lift":
			// Same baseline moves gently upwards for the whole verse.
			drift.Y = (-4*flow + 1.2*(1-in) - 1.2*out) * amp
		case "glide":
			// Whole phrase travels horizontally; mirror the reading direction.
			drift.X = rt * (5*flow + 1.5*out - 1.5*(1-in))
		case "pulse":
			// The actual held word expands and contracts in its own cue;
			// no scale jump at word boundaries and no duplicate outline.
			limit := min(float32(.055), 10/max(1, d.inkWidth), max(0, (d.short-d.height-2)/max(1, d.height)))
			scale += limit * taskbarPulseProgress(word, l, f.pos, timed, phase)
		default:
			// Dissolve: individual words gently disperse through the entire
			// line (different offsets), with the original entrance and exit.
			drift.X = rt * spread * (6*flow + 7*out) * amp
			drift.Y = (flow*(1.9+2.2*spread) + 3.5*(1-in) - 4.5*out) * amp
			// The current cue remains neutral white; only the neighboring
			// ink ever breathes slightly as the connected phrase drifts.
			// Do not introduce any extra glow, outline or second draw.
		}
		return white.Alpha(ink * k), ui.TextShadow{}, drift, scale
	})
}

// The desktop can let a word exit after its replacement enters in a
// separate view; the narrow strip cannot. End the stagger precisely at the
// handoff, compressing late tails only when the authored words have ended.
func taskbarDissolveWord(f deskFade, i int, sung time.Duration) (in, out float32) {
	in, _ = f.easedWord(i, sung)
	if f.change <= 0 {
		return
	}
	step := deskOutSpan / time.Duration(max(1, f.n-1))
	from := max(f.change-deskOutFrom+time.Duration(i)*step, sung, f.at+min(350*time.Millisecond, max(0, (f.change-f.at)/2)))
	if from >= f.change || f.pos <= from {
		return
	}
	out = deskOut(clamp01(float32(f.pos-from) / float32(min(deskOutTime, f.change-from))))
	return
}

func taskbarDissolveMotion(f deskFade, pieces []taskbarWordPiece, l lyrics.Line, timed bool) (active bool, wait time.Duration) {
	// Schedule only where a visible, time-varying envelope is active. The
	// remaining line/word boundaries are handled by the existing clock.
	window := func(start, end time.Duration) {
		if end <= f.pos || end <= start {
			return
		}
		w := start - f.pos
		if w <= 0 {
			active = true
			return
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
				// During the brief authored attack/release, the ink varies.
				dur := w.End - w.Start
				attack := min(100*time.Millisecond, max(20*time.Millisecond, dur/4))
				release := min(220*time.Millisecond, max(60*time.Millisecond, dur/2))
				window(w.Start, w.Start+attack)
				window(w.End, w.End+release)
			}
		}
	}
	return active, wait
}
