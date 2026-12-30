package app

import (
	"github.com/egoist/mygo/ui"
	"testing"
	"time"
)

func TestFocusedLyricDisplayAlignedBudget(t *testing.T) {
	for _, tc := range []struct{ hz, want int }{{60, 60}, {90, 90}, {120, 120}, {180, 90}} {
		count := 0
		v := ui.NewTesterWith(func(c *ui.Context) {
			ui.Box(c).Fill().Draw(func(p *ui.Painter, r ui.Rect) { count++; p.AnimationFrameRate(lyricPaintFPS(true)) })
		}, 64, 64, ui.TesterOptions{RefreshHz: float32(tc.hz), Now: time.Unix(700, 0)})
		before := count
		v.Advance(time.Second)
		got := count - before
		t.Logf("%d Hz display: %d scheduled foreground frames per second", tc.hz, got)
		if got < tc.want-1 || got > tc.want+1 {
			t.Fatalf("want %d paced frames", tc.want)
		}
	}
}
