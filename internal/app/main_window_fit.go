package app

import "github.com/egoist/mygo"

// Session entry always opens the normal library, even if the native state
// store last saw a narrow vertical reader. Fit the resulting normal window
// to the actual monitor, not just a small reachable corner.
func fittedMainWindowBounds(r, work mygo.Rectangle, normal bool) mygo.Rectangle {
	if work.Width <= 0 || work.Height <= 0 || r.Width <= 0 || r.Height <= 0 {
		return r
	}
	if normal && r.Width < mainWindowMinWidth {
		r.Width = 1180
	}
	if normal && r.Height < mainWindowMinHeight {
		r.Height = 780
	}
	r.Width = min(r.Width, work.Width)
	r.Height = min(r.Height, work.Height)
	r.X = max(work.X, min(r.X, work.X+work.Width-r.Width))
	r.Y = max(work.Y, min(r.Y, work.Y+work.Height-r.Height))
	return r
}
func (a *app) fitMainWindow(normal bool) {
	w := a.win
	if w == nil || w.IsMaximized() || w.IsFullScreen() || w.IsMinimized() {
		return
	}
	r := w.Bounds()
	d := mygo.Screen.DisplayMatching(r)
	fit := fittedMainWindowBounds(r, d.WorkArea, normal)
	if fit != r {
		w.SetBounds(fit)
	}
}
