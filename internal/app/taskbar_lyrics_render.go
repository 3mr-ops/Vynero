package app

import (
	"github.com/go-text/typesetting/segmenter"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/lyrics"
)

var taskbarLyricBackgrounds = []struct{ id, label string }{
	{"", "Contrast wash"}, {"clear", "Clear"}, {"frost", "Frost"}, {"album", "Album wash"}, {"nothing", "Nothing dots"}, {"velvet", "Velvet Room"},
}
var taskbarLyricPresentations = []struct{ id, label string }{
	{"", "Word highlight"}, {"focus", "Word focus"}, {"signal", "Signal reveal"},
}

func taskbarLyricRepaintWait(playing bool, rate float64, wait time.Duration) time.Duration {
	if !playing || wait <= 0 {
		return 0
	}
	return max(time.Millisecond, time.Duration(float64(wait)/max(.1, rate)))
}

func taskbarWordBoundary(line lyrics.Line, pos time.Duration) time.Duration {
	if !line.Timed {
		return 0
	}
	var wait time.Duration
	for _, word := range line.Words {
		for _, at := range []time.Duration{word.Start, word.End} {
			if at > pos && (wait == 0 || at-pos < wait) {
				wait = at - pos
			}
		}
	}
	return wait
}

type taskbarWordPiece struct {
	text        string
	state       int
	first, last int // range of authored intervals; -1 for unaligned text
} // 0 upcoming, 1 sung, 2 current

// Preserve original text, whitespace, punctuation and bidi shaping. Only actual
// provider word timings (Timed) produce per-word highlights; never interpolate.
func taskbarWordPieces(line lyrics.Line, pos time.Duration) ([]taskbarWordPiece, int) {
	p, i, _ := taskbarAlignedPieces(line, pos)
	return p, i
}

// Keep one shape for syllables belonging to a connected word. A recognized
// timing inside that word still lights the whole word; a silent gap between
// its syllables lights nothing. Do not lose later words on the same line.
func taskbarAlignedPieces(line lyrics.Line, pos time.Duration) ([]taskbarWordPiece, int, bool) {
	fallback := func() ([]taskbarWordPiece, int, bool) {
		return []taskbarWordPiece{{line.Text, 2, -1, -1}}, -1, false
	}
	if !line.Timed || len(line.Words) == 0 {
		return fallback()
	}
	pieces := make([]taskbarWordPiece, 0, len(line.Words)*2+1)
	cursor, active := 0, -1
	openJoin := false
	for wi, word := range line.Words {
		token := strings.TrimSpace(word.Text)
		if token == "" {
			continue
		}
		offset := strings.Index(line.Text[cursor:], token)
		if offset < 0 || word.End <= word.Start {
			return fallback()
		}
		start := cursor + offset
		end := start + len(token)
		join := unsafeCueSplit(line.Text, start)
		if join != openJoin || join && start != cursor {
			return fallback()
		}
		if start > cursor {
			pieces = append(pieces, taskbarWordPiece{line.Text[cursor:start], 0, -1, -1})
		}
		state := 0
		if pos >= word.End {
			state = 1
		} else if pos >= word.Start && active < 0 {
			state = 2
		}
		if join {
			i := len(pieces) - 1
			pieces[i].text += line.Text[start:end]
			pieces[i].last = wi
			pieces[i].state = max(pieces[i].state, state)
			if state == 2 {
				active = i
			}
		} else {
			if state == 2 {
				active = len(pieces)
			}
			pieces = append(pieces, taskbarWordPiece{line.Text[start:end], state, wi, wi})
		}
		cursor, openJoin = end, unsafeCueSplit(line.Text, end)
	}
	if cursor == 0 || openJoin {
		return fallback()
	}
	if cursor < len(line.Text) {
		pieces = append(pieces, taskbarWordPiece{line.Text[cursor:], 0, -1, -1})
	}
	return pieces, active, true
}

func unsafeCueSplit(s string, at int) bool {
	if at <= 0 || at >= len(s) {
		return false
	}
	left, _ := utf8.DecodeLastRuneInString(s[:at])
	right, _ := utf8.DecodeRuneInString(s[at:])
	if unicode.IsMark(right) || right == '‍' || left == '‍' {
		return true
	}
	return unicode.Is(unicode.Arabic, left) && unicode.Is(unicode.Arabic, right) && unicode.IsLetter(right) && (unicode.IsLetter(left) || unicode.IsMark(left))
}

func taskbarLyricColors(pieces []taskbarWordPiece, active int, presentation string, alpha float32) []ui.Span {
	spans := make([]ui.Span, 0, len(pieces))
	for _, piece := range pieces {
		ink := float32(.44)
		switch piece.state {
		case 1:
			ink = .56
		case 2:
			ink = 1
		}
		if presentation == "focus" && piece.state != 2 {
			ink = .44
		}
		span := ui.Span{Text: piece.text, Color: white.Alpha(ink * alpha)}
		if presentation == "signal" && piece.state == 2 && active >= 0 {
			span.DottedUnderline = true
			span.DecorationColor = white.Alpha(alpha)
			span.DecorationThickness = 1
			span.UnderlineOffset = 2
		}
		spans = append(spans, span)
	}
	return spans
}

// Keep the active word visible even at minimum strip width. Measure using the
// same rich-text shaper; trim neighbors only if the contiguous phrase cannot
// fit in the available rows, preserving logical order for RTL and CJK.
func taskbarLyricPhrase(c *ui.Context, pieces []taskbarWordPiece, active int, mode string, alpha, width, size float32, rows int, font taskbarLyricTypeface) ([]ui.Span, []taskbarWordPiece) {
	spans := taskbarLyricColors(pieces, active, mode, alpha)
	if (c.Preferences().HighContrast || c.Preferences().ReduceMotion) && active >= 0 {
		spans[active].Color = white.Alpha(alpha)
		spans[active].Underline = true
		spans[active].DecorationColor = white.Alpha(alpha)
		spans[active].DecorationThickness = 1.5
	}
	for i := range spans {
		s := &spans[i]
		s.Font = font.fontForText(s.Text)
		s.Size = size
		s.Weight = font.weight
		s.LetterSpacing = font.tracking * size
	}
	if len(spans) <= 1 {
		return spans, pieces
	}
	anchor := active
	if anchor < 0 {
		anchor = 0
		for i, p := range pieces {
			if p.state == 1 {
				anchor = i
			}
		}
	}
	if mode == "focus" {
		// Isolate the actual cue. In the gap between cues keep the last
		// word in place, unlit; never flash back to the whole phrase.
		return spans[anchor : anchor+1], pieces[anchor : anchor+1]
	}
	if mode == "signal" {
		// Reveal a short trail only as its cues actually arrive. A future
		// word never looks as if it has already been sung.
		spans, pieces = spans[:anchor+1], pieces[:anchor+1]
	}
	// Start at the sung word and expand outwards. No long prefix is ever
	// measured merely to throw it away; word timing, shaping and order survive.
	left, right := anchor, anchor+1
	for step := 1; step <= 6; step++ {
		l, r := left, right
		for l > 0 && strings.TrimSpace(pieces[l-1].text) == "" {
			l--
		}
		if l > 0 {
			l--
		}
		for r < len(spans) && strings.TrimSpace(pieces[r].text) == "" {
			r++
		}
		if r < len(spans) {
			r++
		}
		fit := func(lo, hi int) bool { w, _ := c.MeasureText(0, spans[lo:hi]...); return w <= width }
		if l == left && r == right {
			break
		}
		if fit(l, r) {
			left, right = l, r
		} else if r > right && fit(left, r) {
			right = r
		} else if l < left && fit(l, right) {
			left = l
		} else {
			break
		}
	}
	return spans[left:right], pieces[left:right]
}

type taskbarLyricArtwork struct {
	blur *ui.Bitmap
	tint ui.Color
}

func drawTaskbarLyricSurface(p *ui.Painter, r ui.Rect, background string, alpha float32, art taskbarLyricArtwork) {
	if background == "" || background == "clear" {
		return
	}
	radius := min(float32(10), r.H*.25)
	if background == "nothing" {
		radius = 4
	}
	switch background {
	case "frost":
		p.FillGradient(r, ui.LinearGradient{Angle: 145, From: ui.Hex("#354052").Alpha(.83 * alpha), To: ui.Hex("#19232F").Alpha(.93 * alpha)}, radius)
		p.Stroke(r, ui.Hex("#DCE7F8").Alpha(.36*alpha), radius, 1)
	case "album":
		p.Fill(r, ui.Hex("#15151E").Alpha(.94*alpha), radius)
		p.Clip(r, radius, func() {
			if art.blur != nil {
				w, h := art.blur.Size()
				p.ImageRegion(art.blur, ui.Rect{W: float32(w), H: float32(h)}, r, ui.ImageOptions{Tint: ui.Hex("#FFFFFF").Alpha(alpha)})
			} else if art.tint.A != 0 {
				p.Fill(r, art.tint.Alpha(.7*alpha), 0)
			}
			p.Fill(r, ui.Hex("#101016").Alpha(.63*alpha), 0)
		})
	case "nothing":
		p.Fill(r, ui.Hex("#141414").Alpha(.94*alpha), radius)
		p.Clip(r, radius, func() {
			for x := r.W * .69; x < r.W; x += 5 {
				fade := max(0, (x/r.W-.69)/.31)
				for y := float32(4); y < r.H; y += 5 {
					p.Fill(ui.Rect{X: r.X + x, Y: r.Y + y, W: 2, H: 2}, ui.Hex("#D4D4D4").Alpha(.22*fade*alpha), 1)
				}
			}
		})
		p.Stroke(r, ui.Hex("#5F5F5F").Alpha(.7*alpha), radius, 1)
	case "velvet":
		p.FillGradient(r, ui.LinearGradient{Angle: 90, From: ui.Hex("#331D3D").Alpha(.96 * alpha), To: ui.Hex("#191322").Alpha(.96 * alpha)}, radius)
		p.Clip(r, radius, func() {
			for y := float32(2); y < r.H; y += 4 {
				p.Fill(ui.Rect{X: r.X, Y: r.Y + y, W: r.W, H: 1}, ui.Hex("#F3CCDD").Alpha(.095*alpha), 0)
			}
		})
		p.Stroke(r, ui.Hex("#BD89A7").Alpha(.45*alpha), radius, 1)
	}
}

var taskbarLyricMotions = []struct{ id, label string }{
	{"", "Dissolve"}, {"lift", "Line lift"}, {"glide", "Side glide"}, {"pulse", "Word pulse"}, {"sweep", "Signal sweep"}, {"still", "Still"},
}

const taskbarCueTick = time.Second / 30

func taskbarCueDuration(mode string) time.Duration {
	switch mode {
	case "glide":
		return 680 * time.Millisecond
	case "pulse":
		return 560 * time.Millisecond
	case "sweep":
		return 760 * time.Millisecond
	case "still":
		return 0
	case "":
		return deskInTime
	default:
		return 520 * time.Millisecond
	}
}

// Four short, distinct movements. Word pulse follows real word cues only;
// other movements introduce a line or a line-only page, never cover its text.
type taskbarCuePose struct {
	x, y, scale, rail float32
	wait              time.Duration
}

func taskbarCueAt(mode string, since time.Duration, rtl, reduced bool) taskbarCuePose {
	pose := taskbarCuePose{scale: 1}
	duration := taskbarCueDuration(mode)
	if reduced || since < 0 || since >= duration {
		return pose
	}
	t := float32(since) / float32(duration)
	left := 1 - t
	eased := left * left
	switch mode {
	case "glide":
		pose.x = -12 * eased
		if rtl {
			pose.x = -pose.x
		}
	case "pulse":
		pose.scale = 1 + .09*4*t*left
	case "sweep":
		pose.rail = 1 - eased
	default:
		pose.y = 5 * eased
	}
	pose.wait = min(taskbarCueTick, duration-since)
	return pose
}

type taskbarPhraseKey struct {
	text, font, mode   string
	first              *lyrics.Word
	n                  int
	at, end            time.Duration
	long, short        float32
	timed, hc, reduced bool
}
type taskbarPhraseCache struct {
	arabicID     string
	sizeMode     string
	taskbarScale float64
	timed        bool
	pulseInk     []ui.Span
	key          taskbarPhraseKey
	font         taskbarLyricTypeface
	size         float32
	pages        []string
	spans        []ui.Span
	pieces       []taskbarWordPiece
	dissolve     taskbarDissolveLayout
	bucket       int
	valid        bool
}

func (m *taskbarPhraseCache) setArabicFont(id string) {
	if m.arabicID != id {
		m.arabicID, m.valid = id, false
	}
}

func (m *taskbarPhraseCache) setSizeMode(mode string) {
	if mode != m.sizeMode || m.taskbarScale != 0 {
		m.taskbarScale = 0
		m.sizeMode = mode
		m.valid = false
	}
}
func (m *taskbarPhraseCache) setTaskbarScale(percent float64) {
	if m.taskbarScale != percent {
		m.taskbarScale, m.valid = percent, false
	}
}

func (m *taskbarPhraseCache) textScale() float32 {
	if m.taskbarScale > 0 {
		return float32(m.taskbarScale / 100 * .78)
	}
	return lyricTextScale(m.sizeMode)
}

func (m *taskbarPhraseCache) linePages(c *ui.Context, text string, w float32) []string {
	// Unicode line-break opportunities preserve joined Arabic words, while
	// Japanese and Chinese without ASCII spaces can still page naturally.
	probe := ui.Span{Font: m.font.family, Size: m.size, Weight: m.font.weight, LetterSpacing: m.font.tracking * m.size}
	fits := func(s string) bool {
		probe.Text = strings.TrimSpace(s)
		probe.Font = m.font.fontForText(probe.Text)
		wid, _ := c.MeasureText(0, probe)
		return wid <= w
	}
	if fits(text) {
		return nil
	}
	var seg segmenter.Segmenter
	if seg.InitWithString(text) != nil {
		return nil
	}
	it := seg.LineIterator()
	var pages []string
	start, prev := 0, 0
	for it.Next() {
		unit := it.Line()
		end := unit.OffsetInBytes + unit.LengthInBytes
		if prev > start && !fits(text[start:end]) {
			pages = append(pages, strings.TrimSpace(text[start:prev]))
			start = prev
		}
		prev = end
	}
	if start < len(text) {
		pages = append(pages, strings.TrimSpace(text[start:]))
	}
	return pages
}
func (m *taskbarPhraseCache) prepare(c *ui.Context, l lyrics.Line, pos time.Duration, long, short float32, mode, font string) (cue time.Duration, wait time.Duration) {
	key := taskbarPhraseKey{l.Text, font, mode, nil, len(l.Words), l.At, l.End, long, short, l.Timed, c.Preferences().HighContrast, c.Preferences().ReduceMotion}
	if len(l.Words) > 0 {
		key.first = &l.Words[0]
	}
	w := max(1, long-26)
	if !m.valid || m.key != key {
		*m = taskbarPhraseCache{arabicID: m.arabicID, key: key, valid: true, bucket: -9999, sizeMode: m.sizeMode, taskbarScale: m.taskbarScale}
		m.font = taskbarLyricsTypeface(c, font, l.Text, short)
		m.font.selectArabic(m.arabicID, l.Text)
		m.size = max(11, min(22, max(12, short*.53))*m.textScale()) * m.font.scale
		if mode == "focus" {
			m.size *= 1.18
		}
		// Different scripts have different ascenders/descenders. Fit actual glyph
		// extent, not an arbitrary number of lines estimated from Latin metrics.
		probe := ui.Span{Font: m.font.family, Text: "Åg", Size: m.size, Weight: m.font.weight}
		for _, r := range l.Text {
			if r > 127 {
				probe.Text = l.Text
				break
			}
		}
		probe.Font = m.font.fontForText(probe.Text)
		_, h := c.MeasureText(0, probe)
		if h > short-5 && h > 0 {
			m.size = max(10, m.size*(short-5)/h)
		}
		_, _, m.timed = taskbarAlignedPieces(l, l.At)
		if !m.timed {
			m.pages = m.linePages(c, l.Text, w)
		}
	}
	cue = l.At
	bucket := -1
	// word start and end are distinct change points. Don't pretend a token is
	// being sung during the real spaces between provider cues.
	if m.timed {
		for i, v := range l.Words {
			if pos >= v.End {
				bucket = 2*i + 1
			} else if pos >= v.Start {
				bucket = 2 * i
				cue = v.Start
				break
			} else {
				break
			}
		}
	} else if n := len(m.pages); n > 1 && l.End > l.At {
		hold := (l.End - l.At) / time.Duration(n)
		if hold > 0 {
			bucket = min(n-1, max(0, int((pos-l.At)/hold)))
			cue = l.At + time.Duration(bucket)*hold
			if bucket < n-1 {
				wait = cue + hold - pos
			}
		}
	}
	if m.bucket != bucket || len(m.spans) == 0 {
		pieces, act := taskbarWordPieces(l, pos)
		if len(m.pages) > 0 {
			pieces = []taskbarWordPiece{{m.pages[max(0, bucket)], 2, -1, -1}}
			act = -1
		}
		m.spans, m.pieces = taskbarLyricPhrase(c, pieces, act, mode, 1, w, m.size, 1, m.font)
		if len(m.spans) == 1 {
			sw, _ := c.MeasureText(0, m.spans...)
			if sw > w {
				m.spans[0].Size = max(9, m.spans[0].Size*w/sw)
			}
		}
		m.bucket = bucket
	}
	return
}
func drawTaskbarLyric(c *ui.Context, line lyrics.Line, pos time.Duration, alpha, long, short float32, background, presentation, fontID string, cover taskbarLyricArtwork) {
	var cache taskbarPhraseCache
	drawTaskbarCue(c, &cache, line, pos, alpha, long, short, background, presentation, fontID, "still", cover, false)
}
func drawTaskbarCue(c *ui.Context, cache *taskbarPhraseCache, line lyrics.Line, pos time.Duration, alpha, long, short float32, background, presentation, fontID, motion string, cover taskbarLyricArtwork, animate bool) time.Duration {
	return drawTaskbarReadout(c, cache, line, nil, pos, alpha, long, short, background, presentation, fontID, motion, cover, animate)
}

func drawTaskbarReadout(c *ui.Context, cache *taskbarPhraseCache, line lyrics.Line, next *lyrics.Line, pos time.Duration, alpha, long, short float32, background, presentation, fontID, motion string, cover taskbarLyricArtwork, animate bool) time.Duration {
	return drawTaskbarReadoutClock(c, cache, line, next, pos, alpha, long, short, background, presentation, fontID, motion, cover, animate, 1, nil)
}

// The native strip reads its actual playback clock at paint time; the settings
// specimen uses the frame clock anchored to its synthetic line. Only a
// semantic boundary (new word, crop, page or line) needs a view rebuild.
func drawTaskbarReadoutClock(c *ui.Context, cache *taskbarPhraseCache, line lyrics.Line, next *lyrics.Line, pos time.Duration, alpha, long, short float32, background, presentation, fontID, motion string, cover taskbarLyricArtwork, animate bool, rate float64, live func() time.Duration) time.Duration {
	cue, pageWait := cache.prepare(c, line, pos, long, short, presentation, fontID)
	// On a line-timed song, show the current line in full ink and the next
	// real line more quietly, like the main panel. Never guess word positions.
	context := !cache.timed && presentation == "" && short >= 38 && next != nil &&
		pos < next.At && next.At-line.End <= 4*time.Second && !next.RestOnly && strings.TrimSpace(next.Text) != ""
	reduced, hc := c.Preferences().ReduceMotion, c.Preferences().HighContrast
	if motion != "pulse" && len(cache.pages) < 2 {
		cue = line.At
	}
	rtl := lyricDirection(line.Text) == ui.RightToLeft
	doDissolve := motion == "" && !reduced && !hc
	var fade deskFade
	if doDissolve {
		fade = taskbarDeskFade(cache, line, next, pos, cue)
	}
	pose := taskbarCueAt(motion, pos-cue, rtl, !animate || reduced || motion == "")
	// Sedgwick's hand-drawn p descends to −.551 em (its advertised
	// descender is only −.312). Keep the original stroke inside the strip.
	if fontID == "graffiti" && strings.HasPrefix(cache.font.family, "Sedgwick Ave Display,") && !containsArabicTaskbar(line.Text) {
		pose.y -= cache.size * .18
	}

	spans := cache.spans
	if pose.scale > 1 && cache.timed && !c.Preferences().HighContrast {
		if cap(cache.pulseInk) < len(spans) {
			cache.pulseInk = make([]ui.Span, len(spans))
		}
		cache.pulseInk = cache.pulseInk[:len(spans)]
		copy(cache.pulseInk, spans)
		for i := range spans {
			if cache.pieces[i].state == 2 {
				cache.pulseInk[i].Shadow = ui.NewTextShadow(0, 0, 3, white.Alpha(min(1, (pose.scale-1)/.09)*.7))
			}
		}
		spans = cache.pulseInk
		pose.scale = 1
	}
	// Signal uses a persistent cue ruler. Its authored-word segments advance
	// only at real boundaries. For a line-only source use one continuous
	// line-duration indicator, not pseudo-word segments.
	segments, step, sounding := 0, 0, false
	if presentation == "signal" {
		if cache.timed && len(line.Words) > 0 {
			segments = min(16, len(line.Words))
			if cache.bucket >= 0 {
				i := cache.bucket / 2
				sounding = cache.bucket%2 == 0
				if !sounding {
					i++
				}
				step = min(segments, i*segments/len(line.Words))
			}
		} else if next != nil && next.At > line.At && pos < next.At {
			// A solid (not segmented) track is intentionally distinct
			// from a sequence of synchronized word cues.
			segments = -1
			const stops = 18
			elapsed, total := max(time.Duration(0), pos-line.At), next.At-line.At
			step = int(elapsed * stops / total)
			if animate && !reduced && motion != "still" && step < stops {
				w := max(time.Millisecond, time.Duration(step+1)*total/stops-elapsed)
				if pageWait == 0 || w < pageWait {
					pageWait = w
				}
			}
		} else {
			segments = -1
		}
	}
	ui.Column(c).Size(long, short).Justify(ui.Center).AlignItems(ui.Center).Clip().Padding(1, 7).Draw(func(p *ui.Painter, r ui.Rect) {
		drawTaskbarLyricSurface(p, r, background, alpha, cover)
		if segments != 0 {
			barW := min(float32(120), r.W*.60)
			left, y := r.X+(r.W-barW)/2, r.Y+r.H-3
			ink := white.Alpha(alpha)
			if hc {
				ink = ui.Hex("#FFFFFF").Alpha(alpha)
			}
			if segments < 0 {
				p.Fill(ui.Rect{X: left, Y: y, W: barW, H: 2}, ui.Hex("#697586").Alpha(alpha), 1)
				width := max(float32(3), barW*float32(step)/18)
				if rtl {
					left += barW - width
				}
				p.Fill(ui.Rect{X: left, Y: y, W: width, H: 2}, ink, 1)
			} else {
				d := barW / float32(segments)
				for i := 0; i < segments; i++ {
					x := i
					if rtl {
						x = segments - 1 - i
					}
					h, fill := float32(1), ui.Hex("#647080").Alpha(alpha)
					if i < step {
						fill = ui.Hex("#B5BECA").Alpha(alpha)
					}
					if i == step && sounding {
						fill, h = ink, 3
					}
					p.Fill(ui.Rect{X: left + float32(x)*d, Y: y + 1 - h, W: max(1, d-2), H: h}, fill, 1)
				}
			}
		}
		if pose.rail > 0 {
			w := (r.W - 16) * pose.rail
			x := r.X + 8
			if rtl {
				x = r.X + r.W - 8 - w
			}
			p.Fill(ui.Rect{X: x, Y: r.Y + r.H - 3, W: w, H: 2}, ui.Hex("#D7E5F4").Alpha((1-pose.rail)*.85), 1)
		}
	}).Children(func() {
		if doDissolve {
			// A retained, single shaped line, as the desktop and carousel use:
			// only its ink and very small rise/drift are repainted.
			d := cache.dissolve.prepare(cache, line, long, short)
			fade.n = len(d.shapes)
			yNudge := pose.y
			box := ui.Box(c.Key("dissolve-phrase")).Role(ui.RoleText).Label(d.text).Size(long-14, min(short-3, d.height)).PassThrough()
			if background == "" {
				box.Background(ui.Hex("#101014").Alpha(.8)).Radius(5)
			}
			at := c.Now()
			box.Draw(func(p *ui.Painter, r ui.Rect) {
				frame := fade
				if animate {
					if live != nil {
						frame.pos = live()
					} else {
						frame.pos = pos + time.Duration(float64(p.Now().Sub(at))*rate)
					}
				}
				d.paint(p, r, frame, cache.pieces, line, alpha, cache.timed, yNudge)
				if animate {
					moving, wake := taskbarDissolveMotion(frame, cache.pieces, line, cache.timed)
					if moving {
						p.AnimationFrame()
					} else if real := taskbarLyricRepaintWait(true, rate, wake); real > 0 {
						p.After(real)
					}
				}
			})
		} else {
			text := ui.RichText(c, spans...).Direction(lyricDirection(line.Text)).TextAlign(ui.Center).MaxWidth(max(1, long-14)).MaxLines(1).FontSize(cache.size).Opacity(alpha)
			if motion != "" || hc {
				text.TextShadow(0, 1, 1, ui.Hex("#000000").Alpha(.9))
			}
			// The native RichText layout needs this as its paragraph fallback;
			// a Font on the spans alone cannot set DirectWrite fallback.
			if cache.font.arabicPrimary != "" {
				text.Font(cache.font.fontForText(line.Text))
			}
			if pose.x != 0 || pose.y != 0 {
				text.Translate(pose.x, pose.y)
			}
			if pose.scale != 1 {
				text.Scale(pose.scale, pose.scale)
			}
			if background == "clear" && (motion != "" || hc) {
				text.TextStroke(.7, ui.Hex("#000000"))
			}
			if background == "" {
				text.Background(ui.Hex("#101014").Alpha(.8)).Radius(5).Padding(1, 5)
			}
		}
		if context {
			sz := min(float32(11), short*.24)
			nextFont := taskbarLyricsTypeface(c, fontID, next.Text, short)
			nextFont.selectArabic(cache.arabicID, next.Text)
			label := ui.Text(c.Key("up-next"), next.Text).Font(nextFont.fontForText(next.Text)).FontSize(sz).FontWeight(500).TextColor(ui.Hex("#A3AFBD")).TextAlign(ui.Center).MaxWidth(max(1, long-18)).SingleLine().Direction(lyricDirection(next.Text))
			if (motion != "" || hc) && (background == "" || background == "clear") {
				label.TextShadow(0, 1, 1, ui.Hex("#000000"))
			}
		}
	})
	if doDissolve && animate {
		// The retained painter handles intermediate poses. Rebuild only for
		// the real next cue, so Focus/Signal, shaping and accessibility are
		// updated even while the preceding words sit perfectly still.
		if w := taskbarWordBoundary(line, pos); w > 0 && (pageWait == 0 || w < pageWait) {
			pageWait = w
		}
	}
	if pose.wait > 0 && (pageWait <= 0 || pose.wait < pageWait) {
		return pose.wait
	}
	return pageWait
}

type taskbarLyricFrame struct {
	text  string
	index int
	alpha float32
	wait  time.Duration // time on the song clock until the next visible change
}

// Use the real synchronized song clock, not a local free-running animation.
// This also makes pauses, seeks, track changes and playback speed naturally
// correct. Only the brief transitions need repeated presentation; otherwise
// schedule the exact next boundary. Never guess lyrics for unsynced text.
func taskbarLyricAt(lines []lyrics.Line, pos time.Duration) taskbarLyricFrame {
	if !timed(lines) {
		return taskbarLyricFrame{}
	}
	index := lyrics.Index(lines, pos)
	if index < 0 {
		return taskbarLyricFrame{wait: max(time.Millisecond, lines[0].At-pos)}
	}
	line := lines[index]
	next := time.Duration(0)
	if index+1 < len(lines) {
		next = lines[index+1].At
	}
	// As in sungLine, hold through a short instrumental pause. For a long
	// break or the final line, dissolve one second past its real end.
	end := max(line.At, line.End) + time.Second
	if next != 0 && next-line.End <= 4*time.Second {
		end = next
	} else if next != 0 {
		end = min(end, next)
	}
	if strings.TrimSpace(line.Text) == "" || pos >= end {
		if next > pos {
			return taskbarLyricFrame{wait: next - pos}
		}
		return taskbarLyricFrame{}
	}
	return taskbarLyricFrame{text: line.Text, index: index, alpha: 1, wait: end - pos}
}
