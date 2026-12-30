package ui

import (
	"math"
	"testing"
)

// Public SliderBase consumes input at the constructor return, before any
// chained direction modifier. Hits/keys must follow the rendered rail.
func TestSliderUsesCommittedDirectionOverride(t *testing.T) {
	var value float64 = 20
	explicit, direction := true, LeftToRight
	tt := NewTester(func(c *Context) {
		slider := SliderBase(c, &value, 0, 100).Size(240, 24).Label("Timeline")
		if explicit {
			slider.Direction(direction)
		}
	}, 300, 80)
	tt.SetDirection(RightToLeft)
	check := func(wantRTL bool) {
		t.Helper()
		tt.Frame()
		rail, ok := tt.AccessByRole(RoleSlider, "Timeline")
		if !ok {
			t.Fatal("missing timeline")
		}
		x, y := rail.Bounds.X+rail.Bounds.W*.75, rail.Bounds.Y+rail.Bounds.H/2
		tt.Press(x, y)
		tt.Frame()
		tt.Release(x, y)
		tt.Frame()
		want := 75.0
		if wantRTL {
			want = 25.0
		}
		if math.Abs(value-want) > .5 {
			t.Fatalf("want RTL=%v, physical 75%% click set %.2f, want %.2f", wantRTL, value, want)
		}
		tt.Key(0, KeyRight)
		tt.Frame()
		if wantRTL {
			want--
		} else {
			want++
		}
		if math.Abs(value-want) > .5 {
			t.Fatalf("want RTL=%v, right key set %.2f, want %.2f", wantRTL, value, want)
		}
	}
	check(false)
	explicit = false // same node inherits the RTL context again.
	check(true)
	tt.SetDirection(LeftToRight)
	check(false)
	explicit = true
	direction = RightToLeft
	check(true)
}
