package app

// Native resize starts from a fixed physical edge and a screen-space cursor.
// This common type keeps app state buildable on all platforms.
type taskbarResizeState struct {
	hwnd                              uintptr
	start, end, crossStart, crossEnd  int32
	cursor, initialLength, fixed, dpi int32
	leading, vertical                 bool
}

// length and position represent the same saved DIP size and percentage used
// by the regular placement path. Crossing the centre of the taskbar must not
// change which edge is anchored halfway through a drag.
func (s taskbarResizeState) plan(cursor int32) (start, length int32, preferred, position float64) {
	delta := cursor - s.cursor
	if s.leading {
		delta = -delta
	}
	span := s.end - s.start
	lo, hi := min(span, s.dpi*220/96), min(span, s.dpi*480/96)
	if s.leading {
		hi = min(hi, max(lo, s.fixed-s.start))
	} else {
		hi = min(hi, max(lo, s.end-s.fixed))
	}
	length = min(hi, max(lo, s.initialLength+delta))
	start = s.fixed
	if s.leading {
		start -= length
	}
	start = min(s.end-length, max(s.start, start))
	preferred = float64(length) * 96 / float64(s.dpi)
	if span > length {
		position = 100 * float64(start-s.start) / float64(span-length)
	}
	return
}
