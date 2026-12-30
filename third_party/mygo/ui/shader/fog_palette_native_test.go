//go:build windows

package shader

import (
	"github.com/egoist/mygo/internal/gpu/d3d11"
	"github.com/egoist/mygo/internal/scene"
	"math"
	"os"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"
)

// Read the actual application shader for GPU probes; opt-in outside app repo.
func TestVyneroFogPaletteGPU(t *testing.T) {
	path := os.Getenv("VYNERO_FOG_SOURCE")
	if path == "" {
		t.Skip("requires Vynero fog shader source")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	src := strings.SplitN(string(b), "const fogSource = `", 2)[1]
	src = strings.SplitN(src, "`", 2)[0]
	paletteSrc := "package main\nvar A vec4\nvar B vec4\nvar C vec4\nvar Amount float\n" + src[strings.Index(src, "func oklab("):strings.Index(src, "func Fragment(")] + "\nfunc Fragment(dst vec4,pos vec2) vec4 {uv:=(pos-vec2(0.5))/(rectSize()-vec2(1));return vec4(mixVivid(mixVivid(A.rgb,B.rgb,uv.x),C.rgb,uv.y*Amount),1)}"
	fog, lut := MustCompile(src), MustCompile(paletteSrc)
	makeEffect := func(s *Shader, v *Values, w, h int, images [4]*scene.Image) scene.EffectOp {
		words := append([]uint32(nil), v.words...)
		for i, img := range images {
			if img != nil {
				words[i*2], words[i*2+1] = math.Float32bits(float32(img.W)), math.Float32bits(float32(img.H))
			}
		}
		words[scaleWord-2], words[scaleWord-1], words[scaleWord] = math.Float32bits(float32(w)), math.Float32bits(float32(h)), math.Float32bits(1)
		return scene.EffectOp{Effect: s.fx, Uniforms: words, Images: images}
	}
	deep := [3][3]float32{{.29, .06, .04}, {.04, .16, .29}, {.12, .28, .10}}
	light := [3][3]float32{{.65, .21, .12}, {.2, .43, .69}, {.35, .69, .28}}
	makeLUT := func(colors [3][3]float32, amount float32) *scene.Image {
		c := scene.NewCanvas(128, 128)
		v := lut.NewValues()
		for i, n := range []string{"A", "B", "C"} {
			x := colors[i]
			v.Vec4(lut.Uniform(n), x[0], x[1], x[2], 1)
		}
		v.Float(lut.Uniform("Amount"), amount)
		c.Scene.Width, c.Scene.Height = 128, 128
		c.Scene.Ops = []scene.Op{{Kind: scene.OpEffect, Rect: scene.Rect{W: 128, H: 128}}}
		c.Scene.Effects = []scene.EffectOp{makeEffect(lut, v, 128, 128, [4]*scene.Image{})}
		return c
	}
	images := [4]*scene.Image{makeLUT(deep, .5), makeLUT(light, .6)}
	const w, h = 427, 241
	view := func(mode int, phase float32) *scene.Scene {
		v := fog.NewValues()
		for i, n := range []string{"Deep1", "Deep2", "Deep3"} {
			x := deep[i]
			v.Vec4(fog.Uniform(n), x[0], x[1], x[2], 1)
		}
		for i, n := range []string{"Fog1", "Fog2", "Fog3"} {
			x := light[i]
			v.Vec4(fog.Uniform(n), x[0], x[1], x[2], 1)
		}
		v.Float(fog.Uniform("Time"), phase).Float(fog.Uniform("Bass"), .4).Float(fog.Uniform("CachedPalette"), float32(mode)).Vec2(fog.Uniform("Pos1"), .35, .3).Vec2(fog.Uniform("Pos2"), .73, .7)
		im := [4]*scene.Image{}
		if mode == 1 {
			im = images
		}
		return &scene.Scene{Width: w, Height: h, Clear: scene.Color{A: 255}, Ops: []scene.Op{{Kind: scene.OpEffect, Rect: scene.Rect{W: w, H: h}}}, Effects: []scene.EffectOp{makeEffect(fog, v, w, h, im)}}
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	p0, _, err := d3d11.RenderOffscreen(view(0, 2.4))
	if err != nil {
		t.Fatal(err)
	}
	p1, _, err := d3d11.RenderOffscreen(view(1, 2.4))
	if err != nil {
		t.Fatal(err)
	}
	sum, maxDiff := 0, 0
	for i, x := range p0 {
		d := int(x) - int(p1[i])
		if d < 0 {
			d = -d
		}
		sum += d
		maxDiff = max(maxDiff, d)
	}
	mean := float64(sum) / float64(len(p0))
	t.Logf("native mean delta %.3f/255 max %d", mean, maxDiff)
	if mean > .65 || maxDiff > 4 {
		t.Fatal("palette pixels differ")
	}
	off, err := d3d11.NewOffscreen(w, h)
	if err != nil {
		t.Fatal(err)
	}
	defer off.Release()
	var samples [2][]float64
	for _, mode := range []int{0, 1, 1, 0, 0, 1} {
		for n := range 32 {
			d, e := off.Render(view(mode, 2+float32(n)/60))
			if e != nil {
				t.Fatal(e)
			}
			if n >= 5 {
				samples[mode] = append(samples[mode], float64(d)/float64(time.Millisecond))
			}
			time.Sleep(time.Second / 60)
		}
	}
	for mode, a := range samples {
		sort.Float64s(a)
		t.Logf("cached=%v GPU ms p50 %.4f p90 %.4f", mode == 1, a[len(a)/2], a[len(a)*9/10])
	}
}
