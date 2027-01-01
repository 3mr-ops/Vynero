//go:build windows && (amd64 || arm64)

package windows

import (
	"math"
	"testing"
)

func TestCaptionRevealOptIn(t *testing.T) {
	c := &captionBar{hot: -1, pressed: -1}
	if !c.glyphsVisible() {
		t.Fatal("ordinary caption unexpectedly hidden")
	}
	if !c.updateReveal(true, false) || c.glyphsVisible() {
		t.Fatal("portrait idle caption not hidden")
	}
	for i, b := range []captionButton{buttonMinimize, buttonMaximize, buttonClose} {
		back, fore := c.colors(i, b, true, true)
		if back.a != 1 || fore.a != 0 {
			t.Errorf("hidden %v uses back=%+v fore=%+v", b, back, fore)
		}
		if px := over(fore, 255, back); px != 0x01000000 {
			t.Errorf("hidden %v pixel alpha differs: %#x", b, px)
		}
	}
	if c.updateReveal(true, false) {
		t.Fatal("idle frame requested repaint")
	}
	if !c.updateReveal(true, true) || !c.glyphsVisible() {
		t.Fatal("hover or keyboard header did not reveal")
	}
	if !c.updateReveal(true, false) {
		t.Fatal("header exit did not hide")
	}
	c.hot = 1
	if !c.glyphsVisible() {
		t.Fatal("direct native hover must reveal all glyphs")
	}
	if c.updateReveal(true, true) || c.updateReveal(true, false) {
		t.Fatal("header crossing native child unnecessarily repainted")
	}
	c.hot = -1
	c.pressed = 1
	if !c.glyphsVisible() {
		t.Fatal("native button press hidden")
	}
	c.pressed = -1
	if !c.updateReveal(false, false) || !c.glyphsVisible() {
		t.Fatal("normal caption not restored")
	}
}

// Verify the actual paint inputs and premultiplication against both extremes
// of album artwork, plus contrast in the normal and hovered/pressed states.
func TestPortraitCaptionContrast(t *testing.T) {
	linear := func(n float64) float64 {
		if n <= .04045 {
			return n / 12.92
		}
		return math.Pow((n+.055)/1.055, 2.4)
	}
	luminance := func(px uint32, bg float64) float64 {
		a := float64(px>>24) / 255
		r := float64((px>>16)&255)/255 + (1-a)*bg
		g := float64((px>>8)&255)/255 + (1-a)*bg
		b := float64(px&255)/255 + (1-a)*bg
		return .2126*linear(r) + .7152*linear(g) + .0722*linear(b)
	}
	for _, dpi := range []int{96, 120, 144, 192} {
		bw, h, r := toPx(46, dpi), toPx(32, dpi), toPx(12, dpi)
		for _, state := range []struct{ hot, press, close, fluent bool }{{}, {true, false, false, true}, {true, true, false, true}, {true, false, true, true}, {true, true, true, true}, {true, false, true, false}, {true, true, true, false}} {
			back, fore := portraitCaptionColors(true, state.hot, state.press, state.close, state.fluent)
			center := portraitCaptionPlate(back, bw/2, h/2, bw, h, r)
			if center != back {
				t.Fatal("glyph center clipped")
			}
			for _, bg := range []float64{0, 1} {
				plate := luminance(over(fore, 0, center), bg)
				glyph := luminance(over(fore, 255, center), bg)
				if ratio := (glyph + .05) / (plate + .05); ratio < 3 {
					t.Errorf("contrast %.2f insufficient dpi=%d background=%.0f state=%+v", ratio, dpi, bg, state)
				}
			}
			for _, edge := range [][2]int32{{0, 0}, {bw - 1, h - 1}, {1, h / 2}, {bw - 2, h / 2}} {
				atEdge := portraitCaptionPlate(back, edge[0], edge[1], bw, h, r)
				if atEdge != (rgba{0, 0, 0, 1}) {
					t.Errorf("backing became full-width at dpi=%d point=%v: %+v", dpi, edge, atEdge)
				}
			}
		}
	}
}
