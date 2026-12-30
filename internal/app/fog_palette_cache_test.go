package app

import (
	"github.com/egoist/mygo/ui"
	"testing"
)

func TestFogPaletteLookupKeepsColors(t *testing.T) {
	palettes := []coverPalette{
		{c1: ui.Hex("#e64326"), c2: ui.Hex("#2266ca"), c3: ui.Hex("#91d880"), p1: [2]float32{.2, .3}, p2: [2]float32{.8, .7}, vivid: 1, lightness: .35},
		{c1: ui.Hex("#f4af24"), c2: ui.Hex("#8421ba"), c3: ui.Hex("#145b58"), p1: [2]float32{.3, .3}, p2: [2]float32{.7, .7}, vivid: 1, lightness: .2},
		tintPalette(ui.Hex("#802e72")),
	}
	for n, pal := range palettes {
		var cache fogUniformCache
		for _, phase := range []float32{.4, 2.4, 10} {
			render := func(lut bool) []byte {
				return ui.NewTester(func(c *ui.Context) {
					ui.Box(c).Fill().Draw(func(p *ui.Painter, r ui.Rect) { cache.draw(p, r, pal, phase, .55, false, 0, lut) })
				}, 120, 68).Image().Pix
			}
			a, b := render(false), render(true)
			var sum, maxDiff int
			for i, x := range a {
				d := int(x) - int(b[i])
				if d < 0 {
					d = -d
				}
				sum += d
				maxDiff = max(maxDiff, d)
			}
			mean := float64(sum) / float64(len(a))
			t.Logf("palette %d phase %v mean %.3f max %d", n, phase, mean, maxDiff)
			if mean > .65 || maxDiff > 4 {
				t.Fatalf("visible palette shift")
			}
		}
		if flatFogPalette(pal) == 0 && cache.paletteTex[0] == nil {
			t.Fatal("palette wasn't cached")
		}
	}
}
