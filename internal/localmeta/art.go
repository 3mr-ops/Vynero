package localmeta

import (
	"bytes"
	"errors"
	xdraw "golang.org/x/image/draw"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"path/filepath"
	"strings"
)

const maxArtInput = 12 << 20
const maxArtStored = 5 << 20
const maxArtSide = 1024

func artworkConfig(b []byte) (image.Config, string, error) {
	if len(b) == 0 || len(b) > maxArtInput {
		return image.Config{}, "", errors.New("artwork exceeds size limit")
	}
	c, f, e := image.DecodeConfig(bytes.NewReader(b))
	if e != nil || (f != "jpeg" && f != "png") || c.Width < 1 || c.Height < 1 || c.Width > 8192 || c.Height > 8192 || int64(c.Width)*int64(c.Height) > 16000000 {
		return image.Config{}, "", errors.New("artwork must be a valid JPEG or PNG of at most 16 megapixels")
	}
	return c, f, nil
}
func validArtworkConfig(b []byte) bool { _, _, e := artworkConfig(b); return e == nil }
func normalizeArtwork(b []byte) ([]byte, string, error) {
	c, _, e := artworkConfig(b)
	if e != nil {
		return nil, "", e
	}
	img, _, e := image.Decode(bytes.NewReader(b))
	if e != nil {
		return nil, "", e
	}
	w, h := c.Width, c.Height
	if max(w, h) > maxArtSide {
		if w >= h {
			h = max(1, h*maxArtSide/w)
			w = maxArtSide
		} else {
			w = max(1, w*maxArtSide/h)
			h = maxArtSide
		}
	}
	// NRGBA preserves true alpha; no contrast plate or white backing is painted.
	n := image.NewNRGBA(image.Rect(0, 0, w, h))
	xdraw.BiLinear.Scale(n, n.Bounds(), img, img.Bounds(), xdraw.Src, nil)
	var out bytes.Buffer
	mime := "image/jpeg"
	if n.Opaque() {
		e = jpeg.Encode(&out, n, &jpeg.Options{Quality: 90})
	} else {
		e = png.Encode(&out, n)
		mime = "image/png"
	}
	if e != nil || out.Len() > maxArtStored {
		return nil, "", errors.New("could not normalize local artwork")
	}
	return out.Bytes(), mime, nil
}
func selectedArtwork(path string) ([]byte, string, error) {
	ext := strings.ToLower(filepath.Ext(path))
	if ext != ".png" && ext != ".jpg" && ext != ".jpeg" {
		return nil, "", errors.New("select a local PNG or JPEG artwork")
	}
	f, _, e := openLocal(path, maxArtInput)
	if e != nil {
		return nil, "", e
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, maxArtInput+1))
	if e != nil {
		return nil, "", e
	}
	return normalizeArtwork(b)
}
func validStoredArtwork(b []byte, mime string) bool {
	if len(b) == 0 {
		return mime == ""
	}
	if len(b) > maxArtStored {
		return false
	}
	c, f, e := artworkConfig(b)
	return e == nil && c.Width <= maxArtSide && c.Height <= maxArtSide && mime == "image/"+f
}
