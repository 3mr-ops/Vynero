//go:build windows

package glass

import (
	"github.com/egoist/mygo/internal/gpu/d3d11"
	"github.com/egoist/mygo/internal/scene"
	"runtime"
	"sort"
	"testing"
	"time"
)

func TestNowPlayingGlassGPUCost(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	const w, h = 1920, 1080
	o, err := d3d11.NewOffscreen(w, h)
	if err != nil {
		t.Skip(err)
	}
	defer o.Release()
	mat := paneMaterial(h, 1, .575, true, true).withStrength(.5, 1)
	base := scene.Op{Kind: scene.OpFill, Rect: scene.Rect{W: w, H: h}, Color: scene.Color{R: 44, G: 25, B: 66, A: 255}, Color2: scene.Color{R: 17, G: 19, B: 26, A: 255}, Paint: scene.PaintLinear, Gradient: [4]float32{0, 0, w, h}}
	effect := scene.EffectOp{Effect: Effect, Blur: mat.blur, Params: mat.params()}
	glassOp := scene.Op{Kind: scene.OpEffect, Rect: scene.Rect{W: w, H: h}, Radii: [4]float32{14, 14, 14, 14}, Opacity: 1}
	var samples [2][]float64
	for _, mode := range []int{0, 1, 1, 0, 0, 1} {
		for i := 0; i < 24; i++ {
			s := &scene.Scene{Width: w, Height: h, Clear: scene.Color{A: 255}, Ops: []scene.Op{base}}
			if mode == 1 {
				s.Effects = []scene.EffectOp{effect}
				s.Ops = append(s.Ops, glassOp)
			}
			s.Ops = append(s.Ops, scene.Op{Kind: scene.OpFill, Rect: scene.Rect{X: 800, Y: 250 + float32(i%8), W: 250, H: 35}, Color: scene.Color{A: 255, R: 255, G: 255, B: 255}})
			d, e := o.Render(s)
			if e != nil {
				t.Fatal(e)
			}
			if i >= 4 {
				samples[mode] = append(samples[mode], float64(d)/float64(time.Millisecond))
			}
			time.Sleep(7 * time.Millisecond)
		}
	}
	for m, v := range samples {
		sort.Float64s(v)
		t.Logf("glass=%v: native D3D11 hidden 1920x1080 GPU ms p50 %.3f p90 %.3f", m == 1, v[len(v)/2], v[len(v)*9/10])
	}
}

func TestReducedBackdropGlassGPUCost(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	const w, h = 427, 241
	o, err := d3d11.NewOffscreen(w, h)
	if err != nil {
		t.Skip(err)
	}
	defer o.Release()
	scale := float32(w) / 1920
	mat := paneMaterial(1080, scale, .575, true, true).withStrength(.5, scale)
	mat.rimWidth *= scale
	base := scene.Op{Kind: scene.OpFill, Rect: scene.Rect{W: w, H: h}, Color: scene.Color{R: 44, G: 25, B: 66, A: 255}, Color2: scene.Color{R: 17, G: 19, B: 26, A: 255}, Paint: scene.PaintLinear, Gradient: [4]float32{0, 0, w, h}}
	effect := scene.EffectOp{Effect: Effect, Blur: mat.blur, Params: mat.params()}
	glassOp := scene.Op{Kind: scene.OpEffect, Rect: scene.Rect{W: w, H: h}, Radii: [4]float32{14 * scale, 14 * scale, 14 * scale, 14 * scale}, Opacity: 1}
	var samples []float64
	for i := range 50 {
		s := &scene.Scene{Width: w, Height: h, Clear: scene.Color{A: 255}, Ops: []scene.Op{base, glassOp}, Effects: []scene.EffectOp{effect}}
		d, e := o.Render(s)
		if e != nil {
			t.Fatal(e)
		}
		if i >= 6 {
			samples = append(samples, float64(d)/float64(time.Millisecond))
		}
		time.Sleep(time.Second / 60)
	}
	sort.Float64s(samples)
	t.Logf("cached glass texture 427x241 GPU ms p50 %.3f p90 %.3f", samples[len(samples)/2], samples[len(samples)*9/10])
}

func TestReducedBackdropKeepsGlassAppearance(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// The underlying image is intentionally already smooth, exactly as with
	// Now Playing's fog/wash canvas. Compare the same physical glass at full
	// resolution and at its cached texture resolution.
	render := func(w, h int, scale float32) ([]byte, int, error) {
		mat := paneMaterial(1080, scale, .575, true, true).withStrength(.5, scale)
		mat.rimWidth *= scale
		base := scene.Op{Kind: scene.OpFill, Rect: scene.Rect{W: float32(w), H: float32(h)}, Color: scene.Color{R: 44, G: 25, B: 66, A: 255}, Color2: scene.Color{R: 17, G: 19, B: 26, A: 255}, Paint: scene.PaintLinear, Gradient: [4]float32{0, 0, float32(w), float32(h)}}
		r := 14 * scale
		return d3d11.RenderOffscreen(&scene.Scene{Width: w, Height: h, Clear: scene.Color{A: 255}, Ops: []scene.Op{base, {Kind: scene.OpEffect, Rect: scene.Rect{W: float32(w), H: float32(h)}, Radii: [4]float32{r, r, r, r}, Opacity: 1}}, Effects: []scene.EffectOp{{Effect: Effect, Blur: mat.blur, Params: mat.params()}}})
	}
	const w, h, cw, ch = 1920, 1080, 427, 241
	full, fs, e := render(w, h, 1)
	if e != nil {
		t.Skip(e)
	}
	reduced, rs, e := render(cw, ch, float32(cw)/w)
	if e != nil {
		t.Fatal(e)
	}
	var total float64
	maxDiff, count := 0.0, 0
	for y := 20; y < h-20; y += 2 {
		for x := 20; x < w-20; x += 2 {
			fx := (float64(x)+.5)*cw/w - .5
			fy := (float64(y)+.5)*ch/h - .5
			x0, y0 := int(fx), int(fy)
			dx, dy := fx-float64(x0), fy-float64(y0)
			for k := range 3 {
				p00 := float64(reduced[y0*rs+x0*4+k])
				p10 := float64(reduced[y0*rs+(x0+1)*4+k])
				p01 := float64(reduced[(y0+1)*rs+x0*4+k])
				p11 := float64(reduced[(y0+1)*rs+(x0+1)*4+k])
				p := (p00+(p10-p00)*dx)*(1-dy) + (p01+(p11-p01)*dx)*dy
				d := p - float64(full[y*fs+x*4+k])
				if d < 0 {
					d = -d
				}
				total += d
				maxDiff = max(maxDiff, d)
				count++
			}
		}
	}
	mean := total / float64(count)
	t.Logf("native glass comparison, interior mean channel delta=%.3f / 255, max=%.3f", mean, maxDiff)
	if mean > 1.5 || maxDiff > 8 {
		t.Fatal("cached glass made a visible interior color change")
	}
}
