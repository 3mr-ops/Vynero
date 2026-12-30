package app

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
	"math"
	"testing"
	"time"
	"vinyl/internal/player"
)

func TestFogSingleHueFastPathPixelParity(t *testing.T) {
	for _, hex := range []string{"#795381", "#184528", "#e34c68", "#dedede"} {
		pal := tintPalette(ui.Hex(hex))
		d1, f1 := fogColors(pal.c1, pal)
		render := func(flat float32) *ui.Tester {
			return ui.NewTester(func(c *ui.Context) {
				ui.Box(c).Fill().Draw(func(p *ui.Painter, r ui.Rect) {
					fogShader().Draw(p, r, shader.Options{Uniforms: map[string]any{
						"Time": float32(2.4), "Bass": float32(.55), "Still": float32(0), "Flat": flat,
						"Deep1": d1, "Deep2": d1, "Deep3": d1, "Fog1": f1, "Fog2": f1, "Fog3": f1,
						"Pos1": [2]float32{.355, .25}, "Pos2": [2]float32{.72, .75},
					}})
				})
			}, 96, 54)
		}
		original, fast := render(0).Image(), render(1).Image()
		sum, maxDelta := 0.0, 0
		for i, v := range original.Pix {
			d := int(v) - int(fast.Pix[i])
			if d < 0 {
				d = -d
			}
			maxDelta = max(maxDelta, d)
			sum += float64(d)
		}
		if maxDelta > 2 || sum/float64(len(original.Pix)) > .2 {
			t.Fatalf("%s changed fog pixels: max=%d mean=%v", hex, maxDelta, sum/float64(len(original.Pix)))
		}
		t.Logf("%s fast-path max difference=%d, mean=%.3f", hex, maxDelta, sum/float64(len(original.Pix)))
	}
}

func TestFogTextureBudgetWithFastForeground(t *testing.T) {
	now := time.Unix(1700000000, 0)
	var bd backdropCache
	paints := 0
	v := ui.NewTesterWith(func(c *ui.Context) {
		ui.Box(c).Fill().Draw(func(p *ui.Painter, r ui.Rect) {
			paints++
			bd.draw(p, r, nil, ui.Hex("#795381"), true, true, true, true, true, [player.Bands]float32{}, false, 1)
			// Simulate 180Hz lyric/foreground demand causing extra presents.
			p.AnimationFrameRate(180)
		})
	}, 180, 100, ui.TesterOptions{Dark: true, RefreshHz: 180, Now: now})
	old := bd.paintedDrift
	distinct := 0
	for range 180 {
		v.Advance(time.Second / 180)
		if bd.paintedDrift != old {
			distinct++
			old = bd.paintedDrift
		}
	}
	w, h := bd.canvas.Size()
	oldW, oldH := 180/3+1, 100/3+1
	fraction := float64(w*h*distinct) / float64(oldW*oldH*180)
	if paints < 175 || distinct < 58 || distinct > 61 || fraction > .2 || math.Abs(bd.drift-1) > .55 {
		t.Fatalf("paint=%d, shader=%d, texture=%dx%d, work=%.3f, drift=%v", paints, distinct, w, h, fraction, bd.drift)
	}
	t.Logf("foreground=%d shader=%d workload proxy %.1f%% of uncapped original canvas pixels", paints, distinct, fraction*100)
}
