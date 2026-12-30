package app

import (
	"github.com/egoist/mygo/ui"
	"math"
)

// The active particle count varies from frame to frame. In the main scene
// this shifts every subsequent draw operation, forcing the native differ
// to re-evaluate much larger areas. Keep the exact existing smoke artwork
// in one small transparent texture, at the device pixel scale. The full
// scene now sees one stable image op regardless of live particle count.
type smokeTrailCache struct {
	canvas *ui.Canvas
	scale  float32
}

func (s *smokeTrailCache) paint(p *ui.Painter, wisps *[smokeWisps]smokeWisp, x, y, bass float32, color ui.Color, shown float32) {
	// Bounds include maximum age drift and 3-sigma shadow reach.
	const left, top, right, bottom = 112, 112, 60, 60
	scale := max(p.Scale(), .1)
	ox := float32(math.Floor(float64((x-left)*scale))) / scale
	oy := float32(math.Floor(float64((y-top)*scale))) / scale
	w := int(math.Ceil(float64((left + right + 1) * scale)))
	h := int(math.Ceil(float64((top + bottom + 1) * scale)))
	if w < 1 || h < 1 || w*h > 256*1024 {
		drawSmoke(p, wisps, x, y, p.Now(), bass, color, shown)
		return
	}
	if s.canvas == nil || s.scale != scale {
		s.canvas = ui.NewCanvas(w, h)
		s.scale = scale
	}
	now := p.Now()
	s.canvas.DrawAtScale(p, scale, func(cp *ui.Painter) { drawSmoke(cp, wisps, x-ox, y-oy, now, bass, color, shown) })
	p.Image(s.canvas.Bitmap(), ui.Rect{X: ox, Y: oy, W: float32(w) / scale, H: float32(h) / scale}, ui.FillBox)
}
