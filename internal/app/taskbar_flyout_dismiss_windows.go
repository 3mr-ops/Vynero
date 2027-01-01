//go:build windows

package app

import (
	"github.com/egoist/mygo"
	"time"
	"unsafe"
)

const taskbarFlyoutAwayDelay = 1500 * time.Millisecond
const taskbarFlyoutDismissFade = 240 * time.Millisecond

type taskbarFlyoutAway struct{ since time.Time }

// Keep the popover while the pointer traverses the strip, popover and the
// small gap between them. Returning before the delay cancels dismissal.
func (d *taskbarFlyoutAway) update(now time.Time, inside bool) (hiding, close bool) {
	if inside {
		d.since = time.Time{}
		return false, false
	}
	if d.since.IsZero() {
		d.since = now
	}
	elapsed := now.Sub(d.since)
	return elapsed >= taskbarFlyoutAwayDelay, elapsed >= taskbarFlyoutAwayDelay+taskbarFlyoutDismissFade
}
func taskbarFlyoutContains(r taskbarRect, x, y int32) bool {
	const margin = 9
	return x >= r.left-margin && x < r.right+margin && y >= r.top-margin && y < r.bottom+margin
}
func (a *app) watchTaskbarFlyout(w *mygo.Window) {
	a.watchTaskbarFlyoutUsing(w, func() bool {
		var cursor struct{ x, y int32 }
		ok, _, _ := deskCursor.Call(uintptr(unsafe.Pointer(&cursor)))
		r, valid := taskbarBounds(w.NativeHandle())
		inside := ok == 0 || !valid || taskbarFlyoutContains(r, cursor.x, cursor.y)
		if a.taskbarWidget != nil {
			if anchor, found := taskbarBounds(a.taskbarWidget.NativeHandle()); found && taskbarFlyoutContains(anchor, cursor.x, cursor.y) {
				inside = true
			}
		}
		return inside
	})
}
func (a *app) watchTaskbarFlyoutUsing(w *mygo.Window, near func() bool) {
	away := taskbarFlyoutAway{}
	var poll func()
	poll = func() {
		if a.quitting || a.taskbarFlyout.win != w {
			return
		}
		// A deliberate Play click during pagination must not be silently
		// discarded merely because the pointer leaves before the queue is ready.
		// The normal away delay starts once that short-lived request resolves.
		hiding, close := away.update(time.Now(), near() || a.taskbarFlyout.progress.pending != nil)
		if close {
			a.closeTaskbarFlyout()
			return
		}
		if a.taskbarFlyout.hiding != hiding {
			a.taskbarFlyout.hiding = hiding
			w.Invalidate()
		}
		time.AfterFunc(110*time.Millisecond, func() { mygo.RunOnMain(poll) })
	}
	time.AfterFunc(110*time.Millisecond, func() { mygo.RunOnMain(poll) })
}
