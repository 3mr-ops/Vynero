//go:build windows

package app

import (
	"fmt"

	"time"
	"unsafe"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"vinyl/internal/l10n"
	"vinyl/internal/lyrics"
)

func (s settings) taskbarLyricsPositionValue() float64 {
	if s.TaskbarLyricsPosition == nil {
		return 50
	}
	return min(100, max(0, *s.TaskbarLyricsPosition))
}

func taskbarLyricsWidthValue(width float64) float64 {
	if width == 0 {
		return 360
	}
	return min(800, max(180, width))
}

// Keep the full overlay rectangle within the visible part of the taskbar on
// its actual monitor (including negative desktop coordinates). An auto-hidden
// bar that only exposes a slim edge has no space for lyrics. The player's
// placement remains unchanged; if the two preferences overlap, choose the
// closest free span, shortening only when the requested length won't fit.
func taskbarLyricsFrame(bar, screen, player taskbarRect, dpi int32, preferred, position float64) (taskbarRect, bool) {
	if dpi <= 0 {
		dpi = 96
	}
	px := func(dp int32) int32 { return max(1, dp*dpi/96) }
	vertical := bar.bottom-bar.top > bar.right-bar.left
	visible := taskbarRect{max(bar.left, screen.left), max(bar.top, screen.top), min(bar.right, screen.right), min(bar.bottom, screen.bottom)}
	if visible.left >= visible.right || visible.top >= visible.bottom {
		return taskbarRect{}, false
	}
	start, end := visible.left, visible.right
	crossStart, crossEnd := visible.top, visible.bottom
	if vertical {
		start, end = visible.top, visible.bottom
		crossStart, crossEnd = visible.left, visible.right
	}
	cross := min(px(42), crossEnd-crossStart-px(4))
	minimum := px(160)
	if cross < px(22) || end-start < minimum {
		return taskbarRect{}, false
	}
	length := min(px(int32(taskbarLyricsWidthValue(preferred))), end-start)
	want := taskbarWidgetLeft(start, end, length, position)
	along := want
	if taskbarRectsOverlap(player, visible) {
		blockStart, blockEnd := player.left-px(4), player.right+px(4)
		if vertical {
			blockStart, blockEnd = player.top-px(4), player.bottom+px(4)
		}
		// Use the nearest nonoverlapping span. Full size wins over a shortened
		// strip whenever either side of the player can hold the full lyric.
		bestSize, bestDist := int32(0), int32(1<<31-1)
		for _, span := range [][2]int32{{start, min(end, blockStart)}, {max(start, blockEnd), end}} {
			size := min(length, span[1]-span[0])
			if size < minimum {
				continue
			}
			left := max(span[0], min(span[1]-size, want))
			dist := max(left-want, want-left)
			if size > bestSize || (size == bestSize && dist < bestDist) {
				bestSize, bestDist, along = size, dist, left
			}
		}
		if bestSize == 0 {
			return taskbarRect{}, false
		}
		length = bestSize
	}
	mid := crossStart + (crossEnd-crossStart-cross)/2
	if vertical {
		return taskbarRect{mid, along, mid + cross, along + length}, true
	}
	return taskbarRect{along, mid, along + length, mid + cross}, true
}

func taskbarLyricsBar(display string) uintptr {
	if display == "" {
		return taskbarHandleForDisplay("")
	}
	// Do not surprise the listener by placing their strip on another monitor
	// if the independently selected secondary display disappears.
	for _, candidate := range secondaryTaskbarDisplays() {
		if candidate.id == display {
			return candidate.bar
		}
	}
	return 0
}

func taskbarLyricsScreen(bar uintptr) (taskbarRect, bool) {
	monitor, _, _ := taskbarMonitor.Call(bar, 2)
	if monitor == 0 {
		return taskbarRect{}, false
	}
	info := struct {
		size         uint32
		screen, work taskbarRect
		flags        uint32
	}{size: 40}
	ok, _, _ := taskbarMonitorInfo.Call(monitor, uintptr(unsafe.Pointer(&info)))
	return info.screen, ok != 0
}

func (a *app) hideTaskbarLyricsStrip() {
	if a.taskbarLyricsWindow != nil {
		taskbarShow.Call(a.taskbarLyricsWindow.NativeHandle(), 0)
	}
}

// MyGo enforces DisableMove by adding SWP_NOMOVE to every native
// WM_WINDOWPOSCHANGING, including our own SetWindowPos calls. Keep native
// movement enabled so placement and monitor changes work. IgnoreMouseEvents
// already prevents the listener from dragging or interacting with the strip.
func (a *app) taskbarLyricsWindowOptions(width, height, dpi int32) mygo.WindowOptions {
	return mygo.WindowOptions{
		Title: appName + " · " + l10n.T("Taskbar lyrics"),
		Width: int(width * 96 / dpi), Height: int(height * 96 / dpi),
		Hidden: true, Frameless: true, DisableShadow: true, Transparent: true,
		DisableResize: true, SkipTaskbar: true,
		IgnoreMouseEvents: true, PriorityOverlayFrames: true, Content: ui.View(a.taskbarLyricsView),
	}
}

// Describe the exact first lyric-data gate rather than leaving an enabled
// overlay mysteriously absent. The native placement gates follow separately.
func taskbarLyricDataStatus(enabled, hasTrack, loaded bool, lines []lyrics.Line) string {
	if !enabled {
		return "Taskbar lyrics are disabled."
	}
	if !hasTrack {
		return "Waiting for a song."
	}
	if !loaded {
		return "Loading lyrics."
	}
	if len(lines) == 0 {
		return "No lyrics were returned for this song."
	}
	if !timed(lines) {
		return "This song has no synchronized lyrics."
	}
	return ""
}

func (a *app) setTaskbarLyricsStatus(status string) {
	if a.taskbarLyricsStatus == status {
		return
	}
	a.taskbarLyricsStatus = status
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *app) syncTaskbarLyricsStrip() {
	if !a.settings.TaskbarLyrics {
		a.setTaskbarLyricsStatus("Taskbar lyrics are disabled.")
		if a.taskbarLyricsWindow != nil {
			w := a.taskbarLyricsWindow
			a.taskbarLyricsWindow = nil
			w.Close()
		}
		return
	}
	lines, loaded := a.playbackPlayer().Lyrics()
	if status := taskbarLyricDataStatus(true, a.playbackPlayer().Current() != nil, loaded, lines); status != "" {
		a.setTaskbarLyricsStatus(status)
		a.hideTaskbarLyricsStrip()
		return
	}
	bar := taskbarLyricsBar(a.settings.TaskbarLyricsDisplay)
	if bar == 0 {
		a.setTaskbarLyricsStatus("Selected taskbar is unavailable.")
		a.hideTaskbarLyricsStrip()
		return
	}
	shown, _, _ := taskbarIsVisible.Call(bar)
	bounds, valid := taskbarBounds(bar)
	screen, screenOK := taskbarLyricsScreen(bar)
	if shown == 0 || !valid || !screenOK {
		a.setTaskbarLyricsStatus("Selected taskbar is hidden.")
		a.hideTaskbarLyricsStrip()
		return
	}
	dpi, _, _ := taskbarDPI.Call(bar)
	if dpi == 0 {
		dpi = 96
	}
	foreground, _, _ := taskbarForeground.Call()
	if taskbarFullscreen(foreground, bar, max(1, int32(dpi)*2/96)) {
		a.setTaskbarLyricsStatus("Lyrics are hidden during fullscreen playback.")
		a.hideTaskbarLyricsStrip()
		return
	}
	var playerRect taskbarRect
	var playerHWND uintptr
	if w := a.taskbarWidget; w != nil {
		hwnd := w.NativeHandle()
		visible, _, _ := taskbarIsVisible.Call(hwnd)
		if r, ok := taskbarBounds(hwnd); visible != 0 && ok && taskbarRectsOverlap(r, bounds) {
			playerRect, playerHWND = r, hwnd
		}
	}
	frame, ok := taskbarLyricsFrame(bounds, screen, playerRect, int32(dpi), a.settings.TaskbarLyricsWidth, a.settings.taskbarLyricsPositionValue())
	if !ok {
		a.setTaskbarLyricsStatus("No space remains on the taskbar.")
		a.hideTaskbarLyricsStrip()
		return
	}
	width, height := frame.right-frame.left, frame.bottom-frame.top
	if a.taskbarLyricsWindow != nil {
		if alive, _, _ := taskbarIsWindow.Call(a.taskbarLyricsWindow.NativeHandle()); alive == 0 {
			a.taskbarLyricsWindow = nil
		}
	}
	if a.taskbarLyricsWindow == nil {
		w := mygo.NewWindow(a.taskbarLyricsWindowOptions(width, height, int32(dpi)))
		a.taskbarLyricsWindow = w
		if taskbarDWM.Find() == nil {
			noBorder := uint32(0xfffffffe)
			taskbarDWM.Call(w.NativeHandle(), 34, uintptr(unsafe.Pointer(&noBorder)), 4)
			disableFrame := uint32(1)
			taskbarDWM.Call(w.NativeHandle(), 2, uintptr(unsafe.Pointer(&disableFrame)), 4)
		}
		w.OnClosed(func() {
			if a.taskbarLyricsWindow == w {
				a.taskbarLyricsWindow = nil
			}
		})
	}
	hwnd := a.taskbarLyricsWindow.NativeHandle()
	visible, _, _ := taskbarIsVisible.Call(hwnd)
	old, oldOK := taskbarBounds(hwnd)
	// The two app-owned overlays share the bar's normal Z band. When they
	// are already adjacent, don't let each periodic placement swap them.
	barTopmost := taskbarIsTopmost(bar)
	prev := taskbarPreviousDrawable(hwnd, bar, barTopmost)
	inPlace := visible != 0 && oldOK && old == frame && taskbarIsTopmost(hwnd) == barTopmost &&
		(prev == hwnd || (playerHWND != 0 && prev == playerHWND && taskbarPreviousDrawable(hwnd, playerHWND, barTopmost) == hwnd))
	if inPlace {
		a.setTaskbarLyricsStatus("Ready for synchronized lyrics.")
		return
	}
	taskbarPlaceWindow(hwnd, bar, frame.left, frame.top, width, height, taskbarShowWindow)
	// Do not leave a misplaced shell/window-manager rectangle visible if
	// native placement failed or the bar vanished during an Explorer reload.
	if actual, exists := taskbarBounds(hwnd); !exists || actual != frame || !taskbarAboveBar(hwnd, bar) {
		a.setTaskbarLyricsStatus("Could not position the lyrics window.")
		a.hideTaskbarLyricsStrip()
		return
	}
	a.setTaskbarLyricsStatus("Ready for synchronized lyrics.")
	a.taskbarLyricsWindow.Invalidate()
}

func (a *app) taskbarLyricsView(c *ui.Context) {
	c.Root().Background(ui.Transparent).Clip()
	player := a.playbackPlayer()
	if player.Current() == nil || (a.taskbarLyricsWindow != nil && a.taskbarLyricsStatus != "" && a.taskbarLyricsStatus != "Ready for synchronized lyrics.") {
		return
	}
	lines, loaded := player.Lyrics()
	gap, notes := a.instrumentalGap(c, lines, loaded)
	pos := player.SongPosition()
	f := taskbarLyricAt(lines, pos)
	// Give the existing lyric readout its fade tail before decorating a
	// real instrumental break. Otherwise notes would replace the final
	// held word in the exact frame the authored word ended.
	if notes && pos < gap.From+time.Second && f.text != "" && a.settings.TaskbarLyricsMotion != "still" && !c.Preferences().ReduceMotion && !c.Preferences().HighContrast && !lines[f.index].RestOnly {
		notes = false
		f.wait = min(f.wait, gap.From+time.Second-pos)
	}
	var line lyrics.Line
	if f.text != "" && !notes {
		line = lines[f.index]
		if next := taskbarWordBoundary(line, pos); next > 0 {
			f.wait = min(f.wait, next)
		}
	}
	playing, rate := player.Playing() && player.Ready() && !player.Loading() && !c.WindowHidden(), player.Rate()
	schedule := func(wait time.Duration) {
		if real := taskbarLyricRepaintWait(playing, rate, wait); real > 0 {
			c.After(real)
		}
	}
	if f.text == "" && !notes {
		schedule(f.wait)
		return
	}
	w, h := c.Size()
	if w < 1 || h < 1 {
		return
	}
	cover := a.taskbarLyricArtwork(a.settings.TaskbarLyricsBackground)
	box := ui.Box(c.Key("taskbar-lyrics-line")).Absolute().PassThrough().Center()
	long, short := w, h
	if h > w {
		long, short = h, w
		box.Size(h, w).Left((w - h) / 2).Top((h - w) / 2).Rotate(-90)
	} else {
		box.FillWidth().Height(h).Left(0).Top(0)
	}
	box.Clip().Children(func() {
		if notes {
			bg := a.settings.TaskbarLyricsBackground
			ui.Box(c.Key("taskbar-instrumental-frame")).Size(long, short).Center().PassThrough().Draw(func(p *ui.Painter, r ui.Rect) {
				if bg == "" {
					p.Fill(r, ui.Hex("#111823").Alpha(.86), min(float32(10), r.H*.25))
				} else {
					drawTaskbarLyricSurface(p, r, bg, 1, cover)
				}
			}).Children(func() {
				a.instrumentalNotes(c, gap, min(short*.58, float32(22)), ui.Hex("#FFFFFF"))
			})
			// The shared gap clock schedules its own end; no pending vocal animation.
			return
		}
		a.taskbarLyricsPaint.setArabicFont(a.settings.LyricsArabicFont)
		a.taskbarLyricsPaint.setTaskbarScale(a.settings.taskbarLyricsScaleValue())
		var next *lyrics.Line
		if f.index+1 < len(lines) {
			next = &lines[f.index+1]
		}
		wait := drawTaskbarReadoutClock(c, &a.taskbarLyricsPaint, line, next, pos, 1, long, short, a.settings.TaskbarLyricsBackground, a.settings.TaskbarLyricsPresentation, a.settings.TaskbarLyricsFont, a.settings.TaskbarLyricsMotion, cover, playing, rate, player.SongPosition)
		if wait > 0 && (f.wait == 0 || wait < f.wait) {
			f.wait = wait
		}
		schedule(f.wait)
	})
}
func (a *app) taskbarLyricsPlacementSettings(c *ui.Context, p palette) {
	s := &a.settings
	label := l10n.T("Show taskbar lyrics")
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(13).Grow(1)
		if ui.Switch(c.Key("taskbar-lyrics-enabled"), &s.TaskbarLyrics).Label(label).Changed() {
			a.changed()
		}
	})
	ui.Text(c, l10n.T("Separate synchronized lyrics, fading inside the taskbar. Clicks pass through to Windows; the player stays in place.")).FontSize(12).TextColor(p.muted)
	position, width := s.taskbarLyricsPositionValue(), taskbarLyricsWidthValue(s.TaskbarLyricsWidth)
	for _, control := range []struct {
		label     string
		value     *float64
		low, high float64
	}{
		{"Lyrics position", &position, 0, 100}, {"Lyrics strip width", &width, 180, 800},
	} {
		ui.Row(c.Key(control.label)).Gap(8).AlignItems(ui.Center).Children(func() {
			name := l10n.T(control.label)
			ui.Text(c, name).FontSize(12).TextColor(p.muted)
			ui.Row(c).Direction(ui.LeftToRight).Grow(1).MinWidth(0).Gap(8).AlignItems(ui.Center).Children(func() {
				if ui.Slider(c, control.value, control.low, control.high).Step(1).Label(name).Grow(1).MinWidth(0).Changed() {
					if control.value == &position {
						s.TaskbarLyricsPosition = &position
					} else {
						s.TaskbarLyricsWidth = width
					}
					a.changed()
				}
				if control.value == &position {
					ui.Textf(c, "%.0f%%", position).FontSize(11).FontFeatures("tnum").Width(38)
				} else {
					ui.Textf(c, "%.0f", width).FontSize(11).FontFeatures("tnum").Width(38)
				}
			})
		})
	}
	ui.Text(c, l10n.T("Lyrics monitor")).FontSize(12).TextColor(p.muted)
	ui.Row(c).Gap(6).Wrap().Children(func() {
		choose := func(id, title string) {
			button := motionButton(c.Key("lyrics-monitor-"+id), title).AccessSelected(s.TaskbarLyricsDisplay == id)
			if s.TaskbarLyricsDisplay == id {
				button.TextColor(p.accent)
			}
			if button.Clicked() {
				s.TaskbarLyricsDisplay = id
				a.changed()
			}
		}
		choose("", l10n.T("Primary monitor"))
		for _, display := range secondaryTaskbarDisplays() {
			choose(display.id, fmt.Sprintf("%s %s", l10n.T("Monitor"), display.id[len(display.id)-min(len(display.id), 8):]))
		}
	})
}
