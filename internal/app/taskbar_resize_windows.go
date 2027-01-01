//go:build windows

package app

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"unsafe"
	"vinyl/internal/l10n"
)

func taskbarWidgetWindowOptions(frame taskbarRect, dpi int32, vertical bool, content *ui.Content) mygo.WindowOptions {
	// Native resize is deliberately disabled in BOTH orientations. The custom
	// grip below changes only the long axis in actual monitor pixels. A fixed
	// frameless popup still permits programmatic SetWindowPos dimensions.
	return mygo.WindowOptions{Title: appName + " \u00b7 " + l10n.T("Taskbar player"), Width: int((frame.right-frame.left)*96+dpi/2) / int(dpi), Height: int((frame.bottom-frame.top)*96+dpi/2) / int(dpi), Hidden: true, Frameless: true, DisableShadow: true, Transparent: !vertical, DisableResize: true, UseContentSize: true, SkipTaskbar: true, Content: content}
}

func taskbarCursorAxis(vertical bool) (int32, bool) {
	var pt struct{ x, y int32 }
	ok, _, _ := taskbarResizeCursor.Call(uintptr(unsafe.Pointer(&pt)))
	if vertical {
		return pt.y, ok != 0
	}
	return pt.x, ok != 0
}

func (a *app) resizeTaskbarGrip(grip ui.Element, vertical, leading bool) {
	_, _, pressed := grip.Dragged()
	if !pressed {
		a.finishTaskbarResize(true)
		return
	}
	if a.taskbarWidget == nil {
		return
	}
	hwnd := a.taskbarWidget.NativeHandle()
	cursor, ok := taskbarCursorAxis(vertical)
	if !ok {
		return
	}
	if !a.taskbarSizing {
		bar := taskbarHandleForDisplay(a.settings.TaskbarDisplay)
		bounds, ok := taskbarBounds(bar)
		if !ok {
			return
		}
		dpi, _, _ := taskbarDPI.Call(bar)
		if dpi == 0 {
			dpi = 96
		}
		actual, ok := taskbarBounds(hwnd)
		if !ok {
			return
		}
		// Recompute only the safe cross-axis from the taskbar's current DPI
		// and bounds, never from a resizable native window's transient size.
		safe, side, ok := taskbarWidgetFrame(bounds, int32(dpi), a.settings.TaskbarWidth, a.settings.taskbarPositionValue())
		if !ok || side != vertical {
			return
		}
		state := taskbarResizeState{hwnd: hwnd, start: bounds.left, end: bounds.right, crossStart: safe.top, crossEnd: safe.bottom, cursor: cursor, initialLength: actual.right - actual.left, fixed: actual.left, dpi: int32(dpi), leading: leading, vertical: vertical}
		if vertical {
			state.start, state.end = bounds.top, bounds.bottom
			state.crossStart, state.crossEnd = safe.left, safe.right
			state.initialLength = actual.bottom - actual.top
			state.fixed = actual.top
		}
		if leading {
			state.fixed += state.initialLength
		}
		a.taskbarResize = state
		a.taskbarSizing = true
		a.taskbarSnapEpoch++
		a.closeTaskbarFlyout()
		// The UI's own clipped surface supplies the rounding while dragging;
		// avoid recreating an HWND region at every mouse move. Restore its
		// exact rounded region once the resize has settled.
		taskbarSetRegion.Call(hwnd, 0, 0)
		a.taskbarRegionRadius = ^uintptr(0)
	}
	s := a.taskbarResize
	if s.hwnd != hwnd || s.vertical != vertical {
		a.finishTaskbarResize(false)
		return
	}
	start, length, preferred, position := s.plan(cursor)
	current, ok := taskbarBounds(hwnd)
	if !ok {
		return
	}
	target := taskbarRect{start, s.crossStart, start + length, s.crossEnd}
	if vertical {
		target = taskbarRect{s.crossStart, start, s.crossEnd, start + length}
	}
	if target == current {
		return
	}
	// Keep an existing native window and its mouse capture. No Explorer band
	// scans, region allocation, settings disk writes or redundant invalidates
	// on each pointer event. WM_SIZE drives the native render layout.
	okNative, _, _ := taskbarSetPos.Call(hwnd, 0, uintptr(target.left), uintptr(target.top), uintptr(target.right-target.left), uintptr(target.bottom-target.top), taskbarNoZOrder|taskbarNoActivate|taskbarNoOwnerOrder)
	if okNative != 0 {
		a.settings.TaskbarWidth = preferred
		a.settings.TaskbarFullPosition = &position
	}
}

func (a *app) finishTaskbarResize(save bool) {
	if !a.taskbarSizing {
		return
	}
	a.taskbarSizing = false
	a.taskbarResize = taskbarResizeState{}
	if save {
		a.placeTaskbarWidget()
		a.changed()
	}
}
