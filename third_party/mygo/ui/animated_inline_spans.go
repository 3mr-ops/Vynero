package ui

import (
	"github.com/egoist/mygo/internal/scene"
	"slices"
)

// InlineSpanFrame changes only the paint of one direct text child of a
// RichText. Scale is around the child's original inline box center, exactly
// as Element.Scale. A zero Scale means one. No layout or bidi geometry moves.
type InlineSpanFrame struct {
	// MarkCurrent underlines the exact shaped word without changing its layout.
	MarkCurrent bool
	Color       Color
	Shadow      TextShadow
	Scale       float32
	// KeepInParagraph scales each piece on its own visual line, rather
	// than expanding a wrapped span about its overall inline box. Keep
	// its advance box in the paragraph, reserving any external padding
	// for glyph overhang/antialiasing and glow.
	KeepInParagraph bool
}

// JoinedRTLInk keeps translucent cursive joins from being blended twice.
// It only changes foreground paint of RTL glyphs, not shaping or geometry.
func (e Element) JoinedRTLInk(enabled bool) Element {
	if n := e.node(); n != nil {
		n.joinedRTLInk = enabled
	}
	return e
}

// AnimatedInlineSpans installs a paint-only frame for a paragraph of direct
// plain Text children (one span per child). The callback fills paint styles
// in logical order and may request the next paint with AnimationFrameRate or
// After. The normal paragraph owns layout, wrapping, hit testing and access.
// This is not for selectable, decorated, clipped, or nested rich text.
func (e Element) AnimatedInlineSpans(frame func(*Painter, []InlineSpanFrame)) Element {
	n := e.node()
	if n == nil || n.kind != kindText || frame == nil {
		return e
	}
	var frames []InlineSpanFrame
	var spans []Span
	var transforms []scene.Affine
	var wrapped []inlineLineTransform
	var wrappedOffsets []int
	n.animatedSpans = true
	n.paintFn = func(p *Painter, _ Rect) {
		ts := n.resolvedText()
		x, y := n.x+n.contentX(), n.y+n.contentY()
		saved := p.inline
		p.inline = n
		defer func() { p.inline = saved }()
		var plain spanPaint
		original := n.paintSpans(&plain)
		// If a caller accidentally supplied anything outside the supported
		// structure, draw normally, never suppress its text.
		count := len(n.spans)
		i := 0
		for ch := n.first; ch != nil; ch = ch.next {
			if ch.hidden || ch.first != nil || ch.kind != kindText || ch.transform.set() || i >= count || n.spans[i].Text != ch.text {
				p.textLayout(n.tl, x, y, ts.color, ts, original)
				return
			}
			i++
		}
		if count == 0 || i != count || n.flags&flagSelectable != 0 || n.maxLines > 0 || n.contentSet {
			p.textLayout(n.tl, x, y, ts.color, ts, original)
			return
		}
		frames = slices.Grow(frames[:0], count)[:count]
		spans = slices.Grow(spans[:0], count)[:count]
		transforms = slices.Grow(transforms[:0], count)[:count]
		copy(spans, n.spans)
		clear(frames)
		clear(transforms)
		wrapped = wrapped[:0]
		if len(wrappedOffsets) > 0 {
			clear(wrappedOffsets)
		}
		frame(p, frames)
		scaled := false
		i = 0
		for ch := n.first; ch != nil; ch = ch.next {
			f := frames[i]
			if len(wrappedOffsets) > i {
				wrappedOffsets[i] = len(wrapped)
			}
			spans[i].Color, spans[i].Shadow = f.Color, f.Shadow
			if f.MarkCurrent {
				spans[i].Underline = true
				spans[i].DecorationThickness = 1.5
				spans[i].UnderlineOffset = 2
			}
			spans[i].colorSet, spans[i].shadowSet = true, true
			if f.Scale > 0 && f.Scale != 1 {
				if f.KeepInParagraph {
					if len(wrappedOffsets) != count+1 {
						wrappedOffsets = slices.Grow(wrappedOffsets[:0], count+1)[:count+1]
						clear(wrappedOffsets)
					}
					wrappedOffsets[i] = len(wrapped)
					wrapped = appendBoundedInlineTransforms(wrapped, n, ch, x, y, f.Scale)
				} else {
					cx, cy := ch.x+ch.w*.5, ch.y+ch.h*.5
					transforms[i] = scene.Translation(cx, cy).Mul(scene.Scaling(f.Scale, f.Scale)).Mul(scene.Translation(-cx, -cy))
				}
				scaled = true
			}
			i++
		}
		sp := spanPaint{spans: spans, styles: n.st.spanCache().styles}
		if scaled {
			sp.transforms = transforms
			if len(wrapped) > 0 {
				wrappedOffsets[count] = len(wrapped)
				sp.wrapped, sp.wrappedOffsets = wrapped, wrappedOffsets
			}
		}
		p.textLayout(n.tl, x, y, ts.color, ts, &sp)
	}
	return e
}

// Append one transform per affected visual line, with all disconnected
// bidi fragments on that line sharing an origin. Bounds are laid-out
// geometry; no rewrapping, reshaping or frame-clock changes are required.
func appendBoundedInlineTransforms(dst []inlineLineTransform, para, ch *node, x, y, amp float32) []inlineLineTransform {
	if para.tl == nil || len(ch.frags) == 0 {
		return dst
	}
	contentRight := x + max(0, para.w-para.padX())
	frag := 0
	wrapped := len(ch.frags) > 1 && ch.frags[0].Y != ch.frags[len(ch.frags)-1].Y
	for li, line := range para.tl.Lines {
		if frag >= len(ch.frags) {
			break
		}
		rowY := y + line.Y
		var box Rect
		for frag < len(ch.frags) && ch.frags[frag].Y <= rowY+.01 {
			piece := ch.frags[frag]
			frag++
			if piece.Y < rowY-.01 || piece.W <= 0 {
				continue
			}
			if box.W == 0 {
				box = piece
			} else {
				box = union(box, piece)
			}
		}
		if box.W <= 0 || box.H <= 0 {
			continue
		}
		// A small part of the lyric row's padding may accommodate growth,
		// but reserve the rest for overhang and glow. The bound is based
		// on the parent margin actually present, never on a widened clip.
		left, right := x, contentRight
		if para.parent != nil && para.parent.parent != nil {
			row := para.parent.parent
			left -= min(5, max(0, x-row.x-5))
			right += min(5, max(0, row.x+row.w-contentRight-5))
		}
		if wrapped {
			// Moving a long wrapped piece inward to avoid clipping must
			// not push it through neighboring words. Keep the existing
			// spacing as far as the advance boxes allow.
			for other := para.first; other != nil; other = other.next {
				if other == ch {
					continue
				}
				for _, piece := range other.frags {
					if piece.Y < rowY-.01 || piece.Y > rowY+.01 {
						continue
					}
					if piece.X >= box.X+box.W-.01 {
						right = min(right, max(box.X+box.W, piece.X+1))
					} else if piece.X+piece.W <= box.X+.01 {
						left = max(left, min(box.X, piece.X+piece.W-1))
					}
				}
			}
		}
		scale := min(amp, max(1, (right-left)/box.W))
		if scale == 1 {
			continue
		}
		cx, cy := box.X+box.W*.5, box.Y+box.H*.5
		half := box.W * scale * .5
		// Grow toward the interior once the centered growth would cross
		// an edge. At most reduce amplitude on a full-width fragment.
		shift := max(left+half, min(right-half, cx))
		transform := scene.Translation(shift, cy).Mul(scene.Scaling(scale, scale)).Mul(scene.Translation(-cx, -cy))
		dst = append(dst, inlineLineTransform{line: li, transform: transform})
	}
	return dst
}
