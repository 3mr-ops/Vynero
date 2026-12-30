package ui

import (
	"math"
	"testing"
	"time"
)

func TestAnimatedInlineNeighborRoom(t *testing.T) {
	for _, rtl := range []bool{false, true} {
		words := []string{"Cedar ", "Lantern ", "Meadow"}
		direction := LeftToRight
		if rtl {
			words = []string{"\u0627\u0644\u0641\u062c\u0631 ", "\u0627\u0644\u0645\u0635\u0628\u0627\u062d ", "\u0627\u0644\u0646\u0647\u0631"}
			direction = RightToLeft
		}
		phase := float32(0)
		builds := 0
		v := NewTesterWith(func(c *Context) {
			builds++
			c.Root().Background(RGB(0, 0, 0))
			Column(c).Width(660).Padding(12, 28).Children(func() {
				Column(c).FillWidth().Children(func() {
					r := RichText(c).FillWidth().TextAlign(Center).Direction(direction).FontSize(36).LineHeight(1.25)
					r.Children(func() {
						for i, w := range words {
							Text(c.Key(i), w)
						}
					})
					r.AnimatedInlineSpans(func(p *Painter, f []InlineSpanFrame) {
						f[0] = InlineSpanFrame{Color: RGB(255, 0, 0), KeepInParagraph: true, NeighborRoom: true}
						f[1] = InlineSpanFrame{Color: RGB(40, 40, 255), Scale: 1 + .11*phase, KeepInParagraph: true, NeighborRoom: true}
						f[2] = InlineSpanFrame{Color: RGB(0, 255, 0), KeepInParagraph: true, NeighborRoom: true}
						p.AnimationFrameRate(120)
					})
				})
			})
		}, 680, 150, TesterOptions{RefreshHz: 120})
		centroid := func() [2]float64 {
			im := v.Image()
			var sum [2]float64
			var weight [2]float64
			for y := 0; y < im.Bounds().Dy(); y++ {
				for x := 0; x < im.Bounds().Dx(); x++ {
					p := im.RGBAAt(x, y)
					if p.R > p.G+20 && p.R > p.B+20 {
						sum[0] += float64(x) * float64(p.R)
						weight[0] += float64(p.R)
					}
					if p.G > p.R+20 && p.G > p.B+20 {
						sum[1] += float64(x) * float64(p.G)
						weight[1] += float64(p.G)
					}
				}
			}
			if weight[0] == 0 || weight[1] == 0 {
				t.Fatal("neighbor ink missing")
			}
			return [2]float64{sum[0] / weight[0], sum[1] / weight[1]}
		}
		base := centroid()
		count := builds
		phase = .5
		v.Advance(25 * time.Millisecond)
		mid := centroid()
		phase = 1
		v.Advance(25 * time.Millisecond)
		peak := centroid()
		phase = 0
		v.Advance(25 * time.Millisecond)
		rest := centroid()
		left, right := 0, 1
		if base[0] > base[1] {
			left, right = 1, 0
		}
		if peak[left] >= base[left]-1 || peak[right] <= base[right]+1 {
			t.Fatalf("rtl=%v: neighbors did not separate: base=%v peak=%v", rtl, base, peak)
		}
		if mid[left] >= base[left] || mid[left] < peak[left]-.25 || mid[right] <= base[right] || mid[right] > peak[right]+.25 {
			t.Fatalf("rtl=%v: no intermediate motion: %v %v %v", rtl, base, mid, peak)
		}
		if math.Abs(rest[0]-base[0]) > .05 || math.Abs(rest[1]-base[1]) > .05 || builds != count {
			t.Fatalf("rtl=%v: resting geometry not restored or semantic rebuild: %v -> %v, %d builds", rtl, base, rest, builds-count)
		}
		t.Logf("rtl=%v: visual left %.2f DIP, right %.2f DIP; zero rebuilds", rtl, base[left]-peak[left], peak[right]-base[right])
	}
}
