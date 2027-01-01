package ui

// FocusVisibleWithin is FocusWithin restricted to keyboard-visible focus.
// A pointer click may leave the control focused without showing a focus ring;
// hover-only chrome must not remain revealed because of that pointer focus.
func (e Element) FocusVisibleWithin() bool {
	n := e.node()
	if n == nil {
		return false
	}
	n.markStateRead()
	return n.FocusWithin() && n.c.rt.focusVisible
}
