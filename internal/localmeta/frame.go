package localmeta

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"math"
	"os"

	xdraw "golang.org/x/image/draw"
)

// PictureFrame positions a square viewport over its full source. Zooming out
// to fit a wide or tall picture adds transparent space rather than stretching.
// Position is a fraction of available travel, so both edges are attainable.
type PictureFrame struct{ Zoom, X, Y float64 }

func CenterFrame() PictureFrame { return PictureFrame{1, .5, .5} }
func (f PictureFrame) valid() bool {
	return f.Zoom >= 1./maxArtSide && f.Zoom <= 4 && f.X >= 0 && f.X <= 1 && f.Y >= 0 && f.Y <= 1
}
func (f PictureFrame) Rect(w, h int) image.Rectangle {
	if w <= 0 || h <= 0 {
		return image.Rectangle{}
	}
	if !f.valid() {
		f = CenterFrame()
	}
	side := max(1, min(max(w, h), int(math.Round(float64(min(w, h))/f.Zoom))))
	x := int(math.Round(f.X * float64(w-side)))
	y := int(math.Round(f.Y * float64(h-side)))
	return image.Rect(x, y, x+side, y+side)
}

type FramedArtwork struct {
	Source []byte // normalized selected artwork, not a path
	Frame  PictureFrame
}

// ReadSelectedArtwork opens only the image explicitly chosen by the local
// picker; it applies the same size, format and local-disk checks as Save.
func ReadSelectedArtwork(path string) ([]byte, error) {
	b, _, e := selectedArtwork(path)
	return b, e
}
func renderFramedArtwork(f *FramedArtwork) ([]byte, string, error) {
	if f == nil || !f.Frame.valid() {
		return nil, "", errors.New("invalid framing")
	}
	c, format, err := artworkConfig(f.Source)
	if err != nil || !validStoredArtwork(f.Source, "image/"+format) {
		return nil, "", errors.New("invalid framing source")
	}
	crop := f.Frame.Rect(c.Width, c.Height)
	if crop == image.Rect(0, 0, c.Width, c.Height) {
		return f.Source, "image/" + format, nil
	}
	img, _, err := image.Decode(bytes.NewReader(f.Source))
	if err != nil {
		return nil, "", err
	}
	out := image.NewNRGBA(image.Rect(0, 0, crop.Dx(), crop.Dy()))
	xdraw.Draw(out, out.Bounds(), img, crop.Min, xdraw.Src)
	var b bytes.Buffer
	mime := "image/png"
	if out.Opaque() {
		mime = "image/jpeg"
		err = jpeg.Encode(&b, out, &jpeg.Options{Quality: 92})
	} else {
		err = png.Encode(&b, out)
	}
	if err != nil || b.Len() > maxArtStored {
		return nil, "", errors.New("could not frame artwork")
	}
	return b.Bytes(), mime, nil
}

// The active rendered cover stays in the existing atomic metadata record.
// Keep its bounded, uncropped source separate so normal playback/library
// reads never decode or retain a second artwork. Sidecars are per track.
func sourceName(key, hash string) string { return key + ".frame-" + hash }
func readFrameSource(root *os.Root, key, hash string) ([]byte, error) {
	if !validKey(key) || !validKey(hash) {
		return nil, errors.New("invalid artwork source identity")
	}
	name := sourceName(key, hash)
	st, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() || st.Size() < 1 || st.Size() > maxArtStored {
		return nil, errors.New("invalid artwork source")
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	now, err := f.Stat()
	if err != nil || !os.SameFile(st, now) {
		return nil, errors.New("artwork source changed")
	}
	data, err := io.ReadAll(io.LimitReader(f, maxArtStored+1))
	if err != nil || len(data) > maxArtStored || fmt.Sprintf("%x", sha256.Sum256(data)) != hash {
		return nil, errors.New("artwork source damaged")
	}
	return data, nil
}
func stageFrameSource(root *os.Root, key string, src []byte) (string, error) {
	hash := fmt.Sprintf("%x", sha256.Sum256(src))
	if _, err := readFrameSource(root, key, hash); err == nil {
		return hash, nil
	}
	if err := writePrivateBlob(root, sourceName(key, hash), src); err != nil {
		return "", err
	}
	return hash, nil
}
func discardFrameSource(root *os.Root, key, hash string) {
	if validKey(key) && validKey(hash) {
		_ = root.Remove(sourceName(key, hash))
	}
}

// ArtworkForFraming is an explicit editor-only action, not run by the
// visualizers or on every track. A saved source can be reframed even after
// the originally selected picture has been moved off the computer.
func (s *Store) ArtworkForFraming(path, key string) ([]byte, PictureFrame, error) {
	t, err := Read(path)
	if err != nil || t.Key != key || !validKey(key) {
		return nil, PictureFrame{}, errors.New("selected track changed")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	root, err := s.root(false)
	if errors.Is(err, os.ErrNotExist) {
		return t.Artwork, CenterFrame(), nil
	}
	if err != nil {
		return nil, PictureFrame{}, err
	}
	defer root.Close()
	o, ok, err := readRecord(root, key)
	if err != nil {
		return nil, PictureFrame{}, err
	}
	if !ok || o.ArtMode == "" {
		return t.Artwork, CenterFrame(), nil
	}
	if o.ArtMode != "custom" {
		return nil, PictureFrame{}, errors.New("no artwork to frame")
	}
	if o.SourceSHA != "" {
		src, err := readFrameSource(root, key, o.SourceSHA)
		return src, *o.Frame, err
	}
	return o.Art, CenterFrame(), nil
}
