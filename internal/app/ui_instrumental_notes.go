package app

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/l10n"
	"vinyl/internal/lyrics"
)

// Shared across readers. Source identity, timing index and duration invalidate
// the result on a fresh timeline or seek. No clock or worker is retained.
type instrumentalCueCache struct {
	first    *lyrics.Line
	n, index int
	duration time.Duration
	gap      lyrics.Quiet
	ok       bool
}

func (g *instrumentalCueCache) at(lines []lyrics.Line, pos, length time.Duration) (lyrics.Quiet, bool) {
	if len(lines) == 0 || lines[0].Unsynced || pos < 0 || length > 0 && pos >= length {
		return lyrics.Quiet{}, false
	}
	idx := lyrics.Index(lines, pos)
	if g.first != &lines[0] || g.n != len(lines) || g.index != idx || g.duration != length {
		g.first, g.n, g.index, g.duration = &lines[0], len(lines), idx, length
		g.gap, g.ok = lyrics.InstrumentalInterval(lines, pos, length)
	}
	return g.gap, g.ok
}

// Consult the supplied presentation timeline, never an audio stream. Seek,
// track change, buffering, and pause are handled by the normal player
// invalidations. Only a visible, playing window needs the next boundary.
func (a *app) instrumentalGap(c *ui.Context, lines []lyrics.Line, loaded bool) (lyrics.Quiet, bool) {
	pl := a.playbackPlayer()
	if !loaded || pl == nil || pl.Current() == nil || pl.Current().Episode || pl.Current().Local || !pl.Playing() || pl.Loading() || !pl.Ready() || c.WindowHidden() {
		return lyrics.Quiet{}, false
	}
	pos := pl.SongPosition()
	length := pl.Current().Length()
	gap, ok := a.instrumentalCue.at(lines, pos, length)
	if !ok {
		return lyrics.Quiet{}, false
	}
	bound := gap.To
	if pos < gap.From {
		bound = gap.From
	}
	c.After(max(time.Millisecond, time.Duration(float64(bound-pos)/max(.1, pl.Rate()))))
	return gap, pos >= gap.From
}

// A three-note figure using a single reusable vector silhouette.
// No text shaping, sprites, threads or full-window animation loop. The
// notes rise in a staggered, slow 2.4s cycle; this
// is a decorative motion, not an assertion that detected beats are present.
func (a *app) instrumentalNotes(c *ui.Context, gap lyrics.Quiet, size float32, ink ui.Color) {
	pl := a.playbackPlayer()
	tr := pl.Current()
	if tr == nil {
		return
	}
	reduced, high, rtl := c.Preferences().ReduceMotion, c.Preferences().HighContrast, c.Direction() == ui.RightToLeft
	ui.Box(c.Key("instrumental-notes")).Size(size*3.25, size*1.35).Shrink(0).AlignSelf(ui.Center).Role(ui.RoleText).
		Label(l10n.T("Instrumental passage")).PassThrough().Draw(func(p *ui.Painter, r ui.Rect) {
		if pl.Current() != tr || !pl.Playing() || !pl.Ready() || pl.Loading() {
			return
		}
		at := pl.SongPosition()
		if at < gap.From || at >= gap.To {
			return
		}
		drawInstrumentalNotes(p, r, at-gap.From, ink, reduced, high, rtl)
		if !reduced {
			p.AnimationFrameRate(24)
		}
	})
}

// A tilted head, tapered neck and curved pennant share one outline.
// The path is never mutated after initialization so MyGo reuses its mask;
// placement is a transform, not a differently tessellated path per frame.
var restNoteMark = func() *ui.Path {
	p := new(ui.Path)
	return p.MoveTo(13.2, 1.3).
		CubeTo(14.9, 3.8, 20.5, 5.0, 20.0, 9.3).
		QuadTo(19.8, 11.9, 17.1, 14.4).
		QuadTo(19.8, 8.4, 15.3, 7.0).
		LineTo(15.3, 17.3).
		CubeTo(15.3, 20.7, 11.8, 23.1, 8.1, 23.2).
		CubeTo(4.5, 23.3, 2.4, 21.5, 2.6, 19.5).
		CubeTo(2.9, 16.3, 8.2, 13.2, 13.1, 15.1).
		LineTo(13.1, 2.0).QuadTo(13.1, 1.5, 13.2, 1.3).Close()
}()

func drawInstrumentalNotes(p *ui.Painter, r ui.Rect, elapsed time.Duration, ink ui.Color, reduced, high, rtl bool) {
	s := min(r.W/3.25, r.H/1.35)
	if s < 2 {
		return
	}
	for i := range 3 {
		column := i
		if rtl {
			column = 2 - i
		}
		wave := float32(0)
		if !reduced {
			wave = float32(math.Sin(float64(elapsed%(2400*time.Millisecond))/float64(2400*time.Millisecond)*2*math.Pi - float64(i)*1.3))
		}
		x := r.X + r.W*.5 + (float32(column)-1)*s*.92
		y := r.Y + r.H*.5 - wave*s*.095
		k := s
		if i != 1 {
			k *= .82
		}
		color := ink
		if !high {
			color = ink.Alpha(.85 + .12*wave)
		}
		xform := ui.Scaling(k/24, k/24).Then(ui.Translation(x-k*.48, y-k*.51))
		p.Transform(xform, 0, 0, func() { p.FillPath(restNoteMark, color) })
	}
}
