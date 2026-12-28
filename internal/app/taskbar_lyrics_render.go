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
	text  string
	state int
} // 0 upcoming, 1 sung, 2 current

// Preserve original text, whitespace, punctuation and bidi shaping. Only actual
// provider word timings (Timed) produce per-word highlights; never interpolate.
func taskbarWordPieces(line lyrics.Line, pos time.Duration) ([]taskbarWordPiece, int) {
	fallback := []taskbarWordPiece{{line.Text, 2}}
	if !line.Timed || len(line.Words) == 0 {
		return fallback, -1
	}
	pieces := make([]taskbarWordPiece, 0, len(line.Words)*2+1)
	cursor, active := 0, -1
	for _, word := range line.Words {
		token := strings.TrimSpace(word.Text)
		if token == "" {
			continue
		}
		offset := strings.Index(line.Text[cursor:], token)
		if offset < 0 || word.End <= word.Start {
			return fallback, -1
		}
		start := cursor + offset
		end := start + len(token)
		// Do not divide a single connected Arabic word or a combining cluster
		// into separately colored/positioned runs when a provider sends syllables.
		if unsafeCueSplit(line.Text, start) || unsafeCueSplit(line.Text, end) {
			return fallback, -1
		}
		if start > cursor {
			pieces = append(pieces, taskbarWordPiece{line.Text[cursor:start], 0})
		}
		state := 0
		if pos >= word.End {
			state = 1
		} else if pos >= word.Start {
			state = 2
			active = len(pieces)
		}
		pieces = append(pieces, taskbarWordPiece{line.Text[start:end], state})
		cursor = end
	}
	if cursor == 0 {
		return fallback, -1
	}
	if cursor < len(line.Text) {
		pieces = append(pieces, taskbarWordPiece{line.Text[cursor:], 0})
	}
	return pieces, active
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
		color := ui.Hex("#ACB3BF")
		switch piece.state {
		case 1:
			color = ui.Hex("#929AA9")
		case 2:
			color = ui.Hex("#FFFFFF")
		}
		if presentation == "focus" && piece.state != 2 {
			color = ui.Hex("#9D9FAA")
		}
		span := ui.Span{Text: piece.text, Color: color.Alpha(alpha)}
		if piece.state == 2 && active >= 0 {
			span.Background = ui.Hex("#135769")
			span.Underline = true
			span.DecorationThickness = 1.5
			span.UnderlineOffset = 2
			span.PaddingX = 2
			span.Radius = 3
		}
		if presentation == "signal" && piece.state == 2 && active >= 0 {
			span.Underline = false
			span.DottedUnderline = true
			span.DecorationColor = ui.Hex("#FFFFFF").Alpha(alpha)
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
func taskbarLyricPhrase(c *ui.Context, pieces []taskbarWordPiece, active int, mode string, alpha, width, size float32, rows int, font taskbarLyricTypeface) []ui.Span {
	spans := taskbarLyricColors(pieces, active, mode, alpha)
	if c.Preferences().HighContrast && active >= 0 {
		spans[active].Color = ui.Hex("#111318").Alpha(alpha)
		spans[active].Background = ui.Hex("#FFFFFF").Alpha(alpha)
		spans[active].DecorationColor = spans[active].Color
	}
	for i := range spans {
		s := &spans[i]
		s.Font = font.fontForText(s.Text)
		s.Size = size
		s.Weight = font.weight
		if p := pieces[i]; p.state == 2 && active >= 0 {
			s.Weight = min(900, font.weight+100)
		}
		s.LetterSpacing = font.tracking * size
		if mode == "focus" && active >= 0 && i != active {
			s.Size = size * .81
			s.Weight = max(400, font.weight-120)
		}
		if mode == "focus" && i == active {
			s.Weight = min(900, font.weight+100)
		}
	}
	if len(spans) <= 1 {
		return spans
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
		if mode == "focus" && step >= 1 {
			break
		}
	}
	return spans[left:right]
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
	{"", "Line lift"}, {"glide", "Side glide"}, {"pulse", "Word pulse"}, {"sweep", "Signal sweep"}, {"still", "Still"},
}

const taskbarCueMotion = 192 * time.Millisecond
const taskbarCueTick = 25 * time.Millisecond

// Four short, distinct movements. Word pulse follows real word cues only;
// other movements introduce a line or a line-only page, never cover its text.
type taskbarCuePose struct {
	x, y, scale, rail float32
	wait              time.Duration
}

func taskbarCueAt(mode string, since time.Duration, rtl, reduced bool) taskbarCuePose {
	pose := taskbarCuePose{scale: 1}
	if reduced || since < 0 || since >= taskbarCueMotion || mode == "still" {
		return pose
	}
	t := float32(since) / float32(taskbarCueMotion)
	left := 1 - t
	eased := left * left
	switch mode {
	case "glide":
		pose.x = -9 * eased
		if rtl {
			pose.x = -pose.x
		}
	case "pulse":
		pose.scale = 1 + .09*4*t*left
	case "sweep":
		pose.rail = 1 - eased
	default:
		pose.y = 4 * eased
	}
	pose.wait = min(taskbarCueTick, taskbarCueMotion-since)
	return pose
}

type taskbarPhraseKey struct {
	text, font, mode string
	first            *lyrics.Word
	n                int
	at, end          time.Duration
	long, short      float32
	timed, hc        bool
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
	key := taskbarPhraseKey{l.Text, font, mode, nil, len(l.Words), l.At, l.End, long, short, l.Timed, c.Preferences().HighContrast}
	if len(l.Words) > 0 {
		key.first = &l.Words[0]
	}
	w := max(1, long-26)
	if !m.valid || m.key != key {
		*m = taskbarPhraseCache{arabicID: m.arabicID, key: key, valid: true, bucket: -9999, sizeMode: m.sizeMode, taskbarScale: m.taskbarScale}
		m.font = taskbarLyricsTypeface(c, font, l.Text, short)
		m.font.selectArabic(m.arabicID, l.Text)
		m.size = max(11, min(22, max(12, short*.53))*m.textScale()) * m.font.scale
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
		mark, _ := taskbarWordPieces(l, l.At)
		m.timed = l.Timed && len(l.Words) > 0 && (len(mark) > 1 || len(l.Words) == 1 && strings.TrimSpace(l.Words[0].Text) == strings.TrimSpace(l.Text))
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
			pieces = []taskbarWordPiece{{m.pages[max(0, bucket)], 2}}
			act = -1
		}
		m.spans = taskbarLyricPhrase(c, pieces, act, mode, 1, w, m.size, 1, m.font)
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
	cue, pageWait := cache.prepare(c, line, pos, long, short, presentation, fontID)
	if motion != "pulse" && len(cache.pages) < 2 {
		cue = line.At
	}
	rtl := lyricDirection(line.Text) == ui.RightToLeft
	pose := taskbarCueAt(motion, pos-cue, rtl, !animate || c.Preferences().ReduceMotion)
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
		for i, s := range spans {
			if s.Background.A != 0 {
				cache.pulseInk[i].Background = s.Background.Mix(ui.Hex("#7691AA"), min(1, (pose.scale-1)/.09))
			}
		}
		spans = cache.pulseInk
		pose.scale = 1
	}
	ui.Box(c).Size(long, short).Center().Clip().Padding(1, 7).Draw(func(p *ui.Painter, r ui.Rect) {
		drawTaskbarLyricSurface(p, r, background, alpha, cover)
		if pose.rail > 0 {
			w := (r.W - 16) * pose.rail
			x := r.X + 8
			if rtl {
				x = r.X + r.W - 8 - w
			}
			p.Fill(ui.Rect{X: x, Y: r.Y + r.H - 3, W: w, H: 2}, ui.Hex("#D7E5F4").Alpha((1-pose.rail)*.85), 1)
		}
	}).Children(func() {
		text := ui.RichText(c, spans...).Direction(lyricDirection(line.Text)).TextAlign(ui.Center).MaxWidth(max(1, long-14)).MaxLines(1).FontSize(cache.size).TextShadow(0, 1, 1, ui.Hex("#000000").Alpha(.9)).Opacity(alpha)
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
		if background == "clear" {
			text.TextStroke(.7, ui.Hex("#000000"))
		}
		if background == "" {
			text.Background(ui.Hex("#101014").Alpha(.8)).Radius(5).Padding(1, 5)
		}
	})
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
