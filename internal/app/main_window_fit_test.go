package app

import (
	"github.com/egoist/mygo"
	"testing"
)

func TestNormalWindowRestoreFromVertical(t *testing.T) {
	work := mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1032}
	for _, old := range []mygo.Rectangle{{X: 1519, Y: 6, Width: 392, Height: 780}, {X: 1519, Y: 6, Width: 880, Height: 780}, {X: 1519, Y: 6, Width: 1180, Height: 780}} {
		got := fittedMainWindowBounds(old, work, true)
		if got.X < 0 || got.Y < 0 || got.X+got.Width > 1920 || got.Y+got.Height > 1032 || got.Width < mainWindowMinWidth {
			t.Fatalf("invalid normal window: %+v", got)
		}
	}
}
func TestMainWindowRestorePreservesValidAndOtherMonitor(t *testing.T) {
	r := mygo.Rectangle{X: -1600, Y: 100, Width: 1120, Height: 800}
	work := mygo.Rectangle{X: -1920, Y: 0, Width: 1920, Height: 1032}
	if got := fittedMainWindowBounds(r, work, true); got != r {
		t.Fatalf("valid secondary window moved: %+v", got)
	}
	narrow := mygo.Rectangle{X: -392, Y: 100, Width: 392, Height: 780}
	if got := fittedMainWindowBounds(narrow, work, false); got != narrow {
		t.Fatalf("valid vertical window resized: %+v", got)
	}
}
