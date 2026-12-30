package app

import (
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
	"math"
)

// The simple-theme sidebar is the first child of the opaque page gradient.
// Nothing moving is underneath it. Caching this glass pane breaks the
// chain of intersecting backdrop readback regions linking the bottom dock
// to the full-height sidebar and then the title bar on every seekbar paint.
// The two actual bars still refract the scrolling content beneath them.
type browsingGlassKey struct {
	windowW, windowH, scale float32
	rect                    ui.Rect
	radius                  float32
	bg, top, bottom         ui.Color
	material                glass.Glass
	dark, contrast, opaque  bool
}
type browsingGlassCache struct {
	key    browsingGlassKey
	canvas *ui.Canvas
	builds int // deterministic regression counter
}

func browsingPageGradient(p palette, strength float32) ui.LinearGradient {
	return ui.LinearGradient{Angle: 125, Stops: []ui.GradientStop{
		{Color: p.bg.Mix(p.sidebar.Mix(p.accent, .30), strength), At: 0},
		{Color: p.bg, At: .55},
		{Color: p.bg.Mix(p.accent, .20*strength), At: 1},
	}}
}

func (cache *browsingGlassCache) paint(p *ui.Painter, r ui.Rect, windowW, windowH, radius float32, gradient ui.LinearGradient, material glass.Glass) {
	if r.W <= 0 || r.H <= 0 || windowW <= 0 || windowH <= 0 || len(gradient.Stops) != 3 {
		glass.Paint(p, r, radius, material)
		return
	}
	prefs := p.Preferences()
	scale := max(p.Scale(), .1)
	key := browsingGlassKey{windowW: windowW, windowH: windowH, scale: scale, rect: r, radius: radius, bg: gradient.Stops[1].Color, top: gradient.Stops[0].Color, bottom: gradient.Stops[2].Color, material: material, dark: p.Theme().Dark, contrast: prefs.HighContrast, opaque: prefs.ReduceTransparency}
	// The exact device-pixel rectangle of the pane, plus the same surrounding
	// background needed by its optics. Keep the texture narrow (~1 MB at
	// 1080p), and preserve the original coordinates of the page gradient.
	const margin = 96
	x0 := int(math.Round(float64(r.X * scale)))
	y0 := int(math.Round(float64(r.Y * scale)))
	x1 := int(math.Round(float64((r.X + r.W) * scale)))
	y1 := int(math.Round(float64((r.Y + r.H) * scale)))
	l := max(0, x0-int(margin*scale))
	t := max(0, y0-int(margin*scale))
	rr := min(int(math.Round(float64(windowW*scale))), x1+int(margin*scale))
	b := min(int(math.Round(float64(windowH*scale))), y1+int(margin*scale))
	if rr <= l || b <= t || x1 <= x0 || y1 <= y0 || (rr-l)*(b-t) > 2_097_152 {
		glass.Paint(p, r, radius, material)
		return
	}
	if cache.canvas == nil || cache.key != key {
		cache.key = key
		if cache.canvas == nil {
			cache.canvas = ui.NewCanvas(rr-l, b-t)
		} else if cw, ch := cache.canvas.Size(); cw != rr-l || ch != b-t {
			cache.canvas = ui.NewCanvas(rr-l, b-t)
		}
		cache.builds++
		cache.canvas.DrawAtScale(p, scale, func(cp *ui.Painter) {
			dx, dy := float32(l)/scale, float32(t)/scale
			cp.FillGradient(ui.Rect{X: -dx, Y: -dy, W: windowW, H: windowH}, gradient, 0)
			glass.Paint(cp, ui.Rect{X: r.X - dx, Y: r.Y - dy, W: r.W, H: r.H}, radius, material)
		})
	}
	p.ImageRegion(cache.canvas.Bitmap(), ui.Rect{X: float32(x0 - l), Y: float32(y0 - t), W: float32(x1 - x0), H: float32(y1 - y0)}, r, ui.ImageOptions{})
}
