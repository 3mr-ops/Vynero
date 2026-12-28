package app

import (
	"time"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/l10n"
)

// An empty *completed* lyric lookup may collapse the optional side reader.
// Pending loads retain the previous geometry; queue selection is explicit
// and cannot be changed by background lyrics completion.
func (a *app) syncNoLyricsReader() {
	tr := a.playbackPlayer().Current()
	if tr == nil || tr.Episode {
		a.npLyricsMissing = false
		return
	}
	if a.npPane == paneQueue {
		return
	}
	lines, done := a.playbackPlayer().Lyrics()
	if done {
		a.npLyricsMissing = len(lines) == 0
	}
}

func (a *app) noLyricsReaderHidden() bool {
	return a.npLyricsMissing && a.npPane == paneLyrics && !a.playbackPlayer().ShowsVideo()
}

var npReaderMotion = ui.Animation{Duration: 320 * time.Millisecond, Ease: ui.CubicBezier(.2, .72, .24, 1), PacedFPS: activePaintFPS}

// A fixed-size media surface rests in the center while the optional reader
// is absent. Animate its sibling's footprint, not the artwork itself, so
// that cover, carousel, disc and controls keep their identity throughout.
func (a *app) sideReaderMotion(c *ui.Context, row ui.Element, gap float32) float32 {
	target := float32(1)
	if a.noLyricsReaderHidden() {
		target = 0
	}
	f := target
	if !c.Preferences().ReduceMotion && !c.WindowHidden() {
		f = row.AnimateTo("side-reader", target, npReaderMotion)
	}
	row.Justify(ui.Center).Gap(gap * f)
	return f
}

// Nothing and Signal traditionally put their lyrics before the cover.
// Change direction only at the centered rest position, never jump the
// physical cover to the other edge when a completed miss begins closing.
func (a *app) sideReaderArtLeads(row ui.Element, f float32) bool {
	type order struct{ lead, closed bool }
	state := ui.Local(row, "side-reader-order", func() order { return order{a.npLyricsMissing, f <= 0} })
	if f <= 0 || state.closed {
		state.lead = a.npLyricsMissing
		state.closed = f <= 0
	}
	return state.lead
}

func (a *app) sideReader(c *ui.Context, f, width float32, draw func()) {
	if f <= 0 || width <= 0 {
		return
	}
	// Keep the content at its full measured size. No shrinking text or
	// changing word wrapping during the transition. Closed controls cannot
	// receive clicks, and do not remain in the accessibility tree.
	shell := ui.Box(c.Key("optional-side-reader")).Width(width * f).Shrink(0).MinWidth(0).MinHeight(0).Clip().Opacity(min(1, f*1.35))
	if a.noLyricsReaderHidden() {
		shell.IgnoreInput(true).AccessHidden(true)
	}
	if f >= 1 {
		// At rest use the original flex measurement, including padding and
		// renderer rounding, not a second approximate layout calculation.
		shell.Grow(1).Basis(0).MinWidth(0)
	}
	shell.Children(func() {
		sheet := ui.Column(c.Key("reader-sheet")).FillHeight().Shrink(0)
		if f >= 1 {
			sheet.FillWidth()
		} else {
			sheet.Width(width)
		}
		sheet.Children(draw)
	})
}

func (a *app) noLyricsQueueToggle(c *ui.Context) {
	on := a.npPane == paneQueue
	label := l10n.T("List")
	if on {
		label = l10n.T("Show lyrics")
	}
	if toggleIconButton(c, iconQueue, 18, white.Alpha(.84), label, on).Tooltip(l10n.T("Show queue list")).FocusRing(true).Clicked() {
		a.afterNowPlayingView(c, func() {
			pane := paneQueue
			if on {
				pane = paneLyrics
			}
			a.jewelSwitchPane(pane)
		})
	}
}
