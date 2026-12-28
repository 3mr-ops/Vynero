package app

import (
	"bytes"
	"fmt"
	"image"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"vinyl/internal/l10n"
	"vinyl/internal/localmeta"
)

// Only the open editor holds an uncropped bitmap. Dragging changes three
// numbers; no intermediate JPEG/PNG or resized bitmap is produced per frame.
type localCoverAsset struct {
	data []byte
	bmp  *ui.Bitmap
	w, h int
}
type localCoverEdit struct {
	asset *localCoverAsset
	pose  localmeta.PictureFrame
}

func localCoverAssetFrom(data []byte) (*localCoverAsset, error) {
	// All callers obtain bounded, normalized images via localmeta.
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	return &localCoverAsset{data, ui.NewBitmap(img), b.Dx(), b.Dy()}, nil
}
func (a *app) loadLocalCoverForEditing(read func() ([]byte, localmeta.PictureFrame, error)) {
	s := &a.localDetails
	if s.busy || !s.open {
		return
	}
	s.busy = true
	session := s.instance
	post := a.localFiles.post
	if post == nil {
		post = a.post
	}
	go func() {
		b, pose, err := read()
		var asset *localCoverAsset
		if err == nil && len(b) > 0 {
			asset, err = localCoverAssetFrom(b)
		}
		post(func() {
			s := &a.localDetails
			if !s.open || s.instance != session {
				return
			}
			s.busy = false
			if err != nil {
				s.notice = "Could not choose artwork."
				return
			}
			if asset != nil {
				s.crop = &localCoverEdit{asset, pose}
			}
		})
	}()
}
func (a *app) chooseLocalDetailArtwork() {
	parent := a.win
	a.loadLocalCoverForEditing(func() ([]byte, localmeta.PictureFrame, error) {
		pose := localmeta.CenterFrame()
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: parent, Title: l10n.T("Choose local cover artwork"), Filters: []mygo.FileFilter{{Name: "PNG / JPEG", Extensions: []string{"png", "jpg", "jpeg"}}}})
		if err != nil || len(paths) != 1 {
			return nil, pose, err
		}
		b, err := localmeta.ReadSelectedArtwork(paths[0])
		return b, pose, err
	})
}
func (a *app) reframeLocalDetailArtwork() {
	s := &a.localDetails
	if s.busy {
		return
	}
	if s.art.Framed != nil && s.artThumb != nil {
		s.crop = &localCoverEdit{s.artThumb, s.art.Framed.Frame}
		return
	}
	i := localIndex(&a.localFiles, localID(s.id))
	if i < 0 {
		return
	}
	path, key, store := a.localFiles.songs[i].path, s.key, a.localStore()
	if store == nil {
		return
	}
	a.loadLocalCoverForEditing(func() ([]byte, localmeta.PictureFrame, error) { return store.ArtworkForFraming(path, key) })
}
func (s *localDetailsEdit) finishLocalCoverFrame(apply bool) {
	if s.crop == nil {
		return
	}
	if apply {
		s.artThumb = s.crop.asset
		s.art = localmeta.ArtworkEdit{Framed: &localmeta.FramedArtwork{Source: s.crop.asset.data, Frame: s.crop.pose}}
		s.notice = "New artwork selected. Save to apply it."
	}
	s.crop = nil
}
func drawLocalCoverFrame(c *ui.Context, asset *localCoverAsset, pose localmeta.PictureFrame, side float32, bed ui.Color) ui.Element {
	box := ui.Box(c).Size(side, side).AlignSelf(ui.Center).Clip().Background(bed)
	if asset != nil {
		crop := pose.Rect(asset.w, asset.h)
		visible := crop.Intersect(image.Rect(0, 0, asset.w, asset.h))
		src := ui.Rect{X: float32(visible.Min.X), Y: float32(visible.Min.Y), W: float32(visible.Dx()), H: float32(visible.Dy())}
		box.Draw(func(p *ui.Painter, r ui.Rect) {
			k := r.W / float32(crop.Dx())
			dst := ui.Rect{X: r.X + float32(visible.Min.X-crop.Min.X)*k, Y: r.Y + float32(visible.Min.Y-crop.Min.Y)*k, W: src.W * k, H: src.H * k}
			p.ImageRegion(asset.bmp, src, dst, ui.ImageOptions{})
		})
	}
	return box
}
func (e *localCoverEdit) drag(dx, dy, side float32) {
	if side <= 0 {
		return
	}
	crop := e.pose.Rect(e.asset.w, e.asset.h)
	// Moving the image right moves the source crop left. One screen pixel
	// is cropSide/previewSide source pixels, including at the extremes.
	k := float64(crop.Dx()) / float64(side)
	if n := e.asset.w - crop.Dx(); n != 0 {
		e.pose.X = max(0, min(1, e.pose.X-float64(dx)*k/float64(n)))
	}
	if n := e.asset.h - crop.Dy(); n != 0 {
		e.pose.Y = max(0, min(1, e.pose.Y-float64(dy)*k/float64(n)))
	}
}
func (a *app) localCoverFrameEditor(c *ui.Context) {
	s := &a.localDetails
	e := s.crop
	p := a.pal
	w, h := c.Size()
	ui.Text(c, l10n.T("Frame artwork")).FontSize(23).FontWeight(700)
	ui.Scroll(c.Key("crop-controls")).MaxHeight(max(100, h-165)).Gap(10).Children(func() {
		ui.Text(c, l10n.T("Drag the picture to reposition it. Zoom in to choose what appears on the square cover.")).FontSize(13).TextColor(p.muted)
		side := min(float32(302), max(float32(86), min(w-84, h-300)))
		drag := drawLocalCoverFrame(c.Key("crop-square"), e.asset, e.pose, side, p.bg).Cursor(ui.CursorGrab).Label(l10n.T("Artwork framing preview"))
		if drag.Dragging() {
			drag.Cursor(ui.CursorGrabbing)
		}
		if dx, dy, held := drag.Dragged(); held && (dx != 0 || dy != 0) {
			e.drag(dx, dy, side)
			a.redraw()
		}
		slider := func(key, label string, v *float64, lo, hi float64, disabled bool) {
			ui.Row(c.Key(key)).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, l10n.T(label)).Width(min(float32(126), w*.27)).FontSize(12).TextColor(p.muted)
				if ui.Slider(c.Key("value"), v, lo, hi).Step(.01).Grow(1).MinWidth(0).Label(l10n.T(label)).Disabled(disabled).Changed() {
					a.redraw()
				}
				ui.Text(c, fmt.Sprintf("%d%%", int(*v*100+.5))).Width(44).FontSize(12)
			})
		}
		minZoom := float64(min(e.asset.w, e.asset.h)) / float64(max(e.asset.w, e.asset.h))
		slider("crop-zoom", "Zoom", &e.pose.Zoom, minZoom, 4, false)
		crop := e.pose.Rect(e.asset.w, e.asset.h)
		slider("crop-x", "Horizontal position", &e.pose.X, 0, 1, crop.Dx() == e.asset.w)
		slider("crop-y", "Vertical position", &e.pose.Y, 0, 1, crop.Dy() == e.asset.h)
	})
	ui.Row(c.Key("crop-actions")).Gap(8).Wrap().Children(func() {
		if motionPrimaryButton(c.Key("crop-accept"), l10n.T("Use this crop")).Clicked() {
			s.finishLocalCoverFrame(true)
		}
		if e.asset.w != e.asset.h && motionButton(c.Key("crop-fit"), l10n.T("Fit whole picture")).Clicked() {
			e.pose = localmeta.CenterFrame()
			e.pose.Zoom = float64(min(e.asset.w, e.asset.h)) / float64(max(e.asset.w, e.asset.h))
		}
		if motionButton(c.Key("crop-reset"), l10n.T("Reset placement")).Clicked() {
			e.pose = localmeta.CenterFrame()
		}
		if motionButton(c.Key("crop-cancel"), l10n.T("Cancel")).Clicked() {
			s.finishLocalCoverFrame(false)
		}
	})
}
