package app

import (
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
	"testing"
	"time"
)

func TestBrowsingGlassCachePixelParity(t *testing.T) {
	for _, rtl := range []bool{false, true} {
		for _, strength := range []float32{.5, 1} {
			var cache browsingGlassCache
			p := palette{bg: ui.Hex("#1b1524"), sidebar: ui.Hex("#40374b"), accent: ui.Hex("#be90dc")}
			g := browsingPageGradient(p, strength)
			material := (glass.Glass{Style: glass.Clear, Clarity: 1 - .85*strength, Tint: p.sidebar.Alpha(.46)}).WithStrength(strength)
			side := ui.Rect{W: 118, H: 240}
			if rtl {
				side.X = 302
			}
			render := func(cached bool) *ui.Tester {
				return ui.NewTesterWith(func(c *ui.Context) {
					ui.Box(c).Fill().Draw(func(p *ui.Painter, r ui.Rect) {
						p.FillGradient(r, g, 0)
						if cached {
							cache.paint(p, side, r.W, r.H, 14, g, material)
						} else {
							glass.Paint(p, side, 14, material)
						}
					})
				}, 420, 240, ui.TesterOptions{Dark: true, Now: time.Unix(700, 0)})
			}
			a, b := render(false).Image(), render(true)
			img := b.Image()
			var sum, peak int
			for y := 0; y < 240; y++ {
				for x := int(side.X); x < int(side.X+side.W); x++ {
					i := a.PixOffset(x, y)
					for k := range 4 {
						d := int(a.Pix[i+k]) - int(img.Pix[i+k])
						if d < 0 {
							d = -d
						}
						sum += d
						peak = max(peak, d)
					}
				}
			}
			mean := float64(sum) / (240 * 118 * 4)
			t.Logf("rtl=%v strength=%.1f mean=%.3f peak=%d", rtl, strength, mean, peak)
			if mean > 1 || peak > 10 {
				t.Fatal("cache visibly changed sidebar glass")
			}
			b.Frame()
			b.Frame()
			if cache.builds != 1 {
				t.Fatalf("unchanged glass rebuilt %d times", cache.builds)
			}
		}
	}
}
