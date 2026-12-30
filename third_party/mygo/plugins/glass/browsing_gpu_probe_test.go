//go:build windows

package glass

import (
	"github.com/egoist/mygo/internal/gpu"
	"github.com/egoist/mygo/internal/gpu/d3d11"
	"github.com/egoist/mygo/internal/scene"
	"image"
	"runtime"
	"sort"
	"testing"
	"time"
)

func TestBrowsingGlassDamageGPU(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	const w, h, sidebar = 1920, 1032, 220
	base := scene.Op{Kind: scene.OpFill, Rect: scene.Rect{W: w, H: h}, Color: scene.Color{R: 43, G: 38, B: 53, A: 255}, Color2: scene.Color{R: 21, G: 18, B: 31, A: 255}, Paint: scene.PaintLinear, Gradient: [4]float32{0, 0, w, h}}
	makeGlass := func(r scene.Rect, clear bool) (scene.Op, scene.EffectOp) {
		m := paneMaterial(min(r.W, r.H), 1, .575, clear, true).withStrength(.5, 1)
		return scene.Op{Kind: scene.OpEffect, Rect: r, Opacity: 1}, scene.EffectOp{Effect: Effect, Blur: m.blur, Params: m.params()}
	}
	side, sidefx := makeGlass(scene.Rect{W: sidebar, H: h}, true)
	top, topfx := makeGlass(scene.Rect{X: sidebar, W: w - sidebar, H: 46}, true)
	dock, dockfx := makeGlass(scene.Rect{X: sidebar, Y: h - 84, W: w - sidebar, H: 84}, false)
	cache := scene.NewCanvas(sidebar+80, h)
	cache.Scene.Width, cache.Scene.Height = sidebar+80, h
	cache.Scene.Ops = []scene.Op{base, side}
	cache.Scene.Effects = []scene.EffectOp{sidefx}
	view := func(mode, n int) *scene.Scene {
		s := &scene.Scene{Width: w, Height: h, Clear: scene.Color{A: 255}, Ops: []scene.Op{base}}
		add := func(op scene.Op, fx scene.EffectOp) {
			op.Start = int32(len(s.Effects))
			s.Effects = append(s.Effects, fx)
			s.Ops = append(s.Ops, op)
		}
		if mode == 0 {
			add(side, sidefx)
		} else {
			s.Ops = append(s.Ops, scene.Op{Kind: scene.OpImage, Image: cache, Rect: scene.Rect{W: sidebar, H: h}, Src: scene.Rect{W: sidebar, H: h}, Opacity: 1})
		}
		for i := range 18 {
			s.Ops = append(s.Ops, scene.Op{Kind: scene.OpFill, Rect: scene.Rect{X: 255 + float32(i%6)*260, Y: 30 + float32(i/6)*330, W: 180, H: 220}, Color: scene.Color{A: 255, R: uint8(50 + i*7), G: 80, B: 130}})
		}
		add(top, topfx)
		add(dock, dockfx)
		s.Ops = append(s.Ops, scene.Op{Kind: scene.OpFill, Rect: scene.Rect{X: 1000 + float32(n%20), Y: h - 31, W: 26, H: 20}, Color: scene.Color{A: 255, R: 255, G: 255, B: 255}})
		return s
	}
	for mode := range 2 {
		var d scene.Differ
		d.Reach = 1
		d.Diff(view(mode, 0))
		d.Remember(view(mode, 0))
		s := view(mode, 1)
		damage, known := d.Diff(s)
		if !known {
			t.Fatal("unknown damage")
		}
		var part gpu.Part
		partial := part.Set(damage, w, h, func(r []image.Rectangle) []image.Rectangle { return d.AddBackdrops(s, r) })
		t.Logf("cached=%v partial=%v region=%s", mode == 1, partial, part.String())
		if mode == 0 && partial {
			t.Fatal("uncached intersecting glass should reproduce full-window damage")
		}
		if mode == 1 && (!partial || part.Bounds().Bottom-part.Bounds().Top > 110) {
			t.Fatal("cached sidebar did not constrain damage to dock")
		}
	}
	off, e := d3d11.NewOffscreen(w, h)
	if e != nil {
		t.Fatal(e)
	}
	defer off.Release()
	var samples [2][]float64
	for _, mode := range []int{0, 1, 1, 0, 0, 1} {
		for n := range 26 {
			d, e := off.Render(view(mode, n))
			if e != nil {
				t.Fatal(e)
			}
			if n >= 4 {
				samples[mode] = append(samples[mode], float64(d)/float64(time.Millisecond))
			}
			time.Sleep(time.Second / 90)
		}
	}
	for mode, v := range samples {
		sort.Float64s(v)
		t.Logf("cached=%v native full GPU ms p50 %.4f, p90 %.4f", mode == 1, v[len(v)/2], v[len(v)*9/10])
	}
}
