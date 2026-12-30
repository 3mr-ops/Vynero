package app

import (
	"github.com/egoist/mygo/ui"
	"testing"
	"time"
)

func TestSmokeTrailCanvasParity(t *testing.T) {
	for _, bass := range []float32{0, .4, 1} {
		for _, shown := range []float32{.4, 1} {
			var cache smokeTrailCache
			render := func(cached bool) *ui.Tester {
				var wisps [smokeWisps]smokeWisp
				return ui.NewTesterWith(func(c *ui.Context) {
					ui.Box(c).Fill().Draw(func(p *ui.Painter, r ui.Rect) {
						p.Fill(r, ui.Hex("#282133"), 0)
						if cached {
							cache.paint(p, &wisps, 193.63, 140.21, bass, ui.Hex("#ecd2ff"), shown)
						} else {
							drawSmoke(p, &wisps, 193.63, 140.21, p.Now(), bass, ui.Hex("#ecd2ff"), shown)
						}
					})
				}, 340, 220, ui.TesterOptions{Dark: true, Now: time.Unix(700, 371000000)})
			}
			a, b := render(false).Image(), render(true).Image()
			var sum, peak int
			for i, x := range a.Pix {
				d := int(x) - int(b.Pix[i])
				if d < 0 {
					d = -d
				}
				sum += d
				peak = max(peak, d)
			}
			mean := float64(sum) / float64(len(a.Pix))
			t.Logf("bass %.1f opacity %.1f mean %.4f max %d", bass, shown, mean, peak)
			if mean > .20 || peak > 7 {
				t.Fatal("particle render changed")
			}
		}
	}
}
