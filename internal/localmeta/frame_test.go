package localmeta

import (
	"bytes"
	"crypto/sha256"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func bandedPicture(t *testing.T) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 180, 60))
	for y := 0; y < 60; y++ {
		for x := 0; x < 180; x++ {
			c := color.NRGBA{18, 30, 210, 120}
			if x < 60 {
				c = color.NRGBA{210, 30, 18, 120}
			} else if x < 120 {
				c = color.NRGBA{18, 210, 30, 120}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	var b bytes.Buffer
	if e := png.Encode(&b, img); e != nil {
		t.Fatal(e)
	}
	return b.Bytes()
}
func frameImg(t *testing.T, b []byte) image.Image {
	t.Helper()
	im, _, e := image.Decode(bytes.NewReader(b))
	if e != nil {
		t.Fatal(e)
	}
	return im
}
func TestLocalFramedCoverPersistsWithoutOriginalsAndKeepsAlpha(t *testing.T) {
	path := wavFixture(t, true, pngFixture(t, 77))
	originalSong, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	originalPicture := bandedPicture(t)
	input := selected(t, ".png", originalPicture)
	b, e := ReadSelectedArtwork(input)
	if e != nil {
		t.Fatal(e)
	}
	dir := t.TempDir()
	s := NewStore(dir)
	orig, e := s.Read(path)
	if e != nil {
		t.Fatal(e)
	}
	left := PictureFrame{Zoom: 2, X: 0, Y: 1}
	out, e := s.Save(path, orig.Key, orig.Details, ArtworkEdit{Framed: &FramedArtwork{b, left}})
	if e != nil {
		t.Fatal(e)
	}
	im := frameImg(t, out.Artwork)
	c := color.NRGBAModel.Convert(im.At(5, 5)).(color.NRGBA)
	if im.Bounds() != image.Rect(0, 0, 30, 30) || c.R < 190 || c.B > 40 || c.A != 120 || out.ArtworkMIME != "image/png" {
		t.Fatal(im.Bounds(), c)
	}
	after, e := os.ReadFile(input)
	if e != nil || !bytes.Equal(after, originalPicture) {
		t.Fatal("selected image was changed", e)
	}
	if e = os.Remove(input); e != nil {
		t.Fatal(e)
	} // user moves the selected original
	s = NewStore(dir)
	d := orig.Details
	d.Title = "My custom title"
	if _, e = s.Save(path, orig.Key, d, ArtworkEdit{}); e != nil {
		t.Fatal(e)
	}
	saved, pose, e := s.ArtworkForFraming(path, orig.Key)
	if e != nil || pose != left || !bytes.Equal(saved, b) {
		t.Fatal("lost original or pose", e, pose)
	}
	out, e = s.Save(path, orig.Key, d, ArtworkEdit{Framed: &FramedArtwork{saved, PictureFrame{Zoom: 1, X: 1, Y: 0}}})
	if e != nil {
		t.Fatal(e)
	}
	c = color.NRGBAModel.Convert(frameImg(t, out.Artwork).At(10, 10)).(color.NRGBA)
	if c.B < 190 || c.R > 40 || c.A != 120 {
		t.Fatal("right side not saved", c)
	}
	if _, e = s.Save(path, orig.Key, d, ArtworkEdit{Framed: &FramedArtwork{saved, PictureFrame{Zoom: math.NaN()}}}); e == nil {
		t.Fatal("accepted invalid framing")
	}
	unchanged, e := s.Read(path)
	if e != nil || !bytes.Equal(unchanged.Artwork, out.Artwork) {
		t.Fatal("failed crop replaced cover", e)
	}
	after, e = os.ReadFile(path)
	if e != nil || sha256.Sum256(after) != sha256.Sum256(originalSong) {
		t.Fatal("mutated song", e)
	}
	// Fit the whole picture with real transparent outer rows.
	fit := PictureFrame{Zoom: 1. / 3, X: .5, Y: .5}
	out, e = s.Save(path, orig.Key, d, ArtworkEdit{Framed: &FramedArtwork{saved, fit}})
	if e != nil {
		t.Fatal(e)
	}
	im = frameImg(t, out.Artwork)
	if im.Bounds() != image.Rect(0, 0, 180, 180) {
		t.Fatal(im.Bounds())
	}
	for _, v := range []struct {
		x, y int
		a    uint32
	}{{90, 0, 0}, {90, 90, 120 * 257}, {90, 179, 0}} {
		_, _, _, a := im.At(v.x, v.y).RGBA()
		if a != v.a {
			t.Fatal("wrong fit", v, a)
		}
	}
	files, e := os.ReadDir(filepath.Join(dir, storeFolder))
	if e != nil || len(files) != 2 {
		t.Fatal("should retain one private source and one active record", len(files), e)
	}
	out, e = s.Reset(path, orig.Key)
	if e != nil {
		t.Fatal(e)
	}
	assertAlpha(t, out, 77)
	files, e = os.ReadDir(filepath.Join(dir, storeFolder))
	if e != nil || len(files) != 0 {
		t.Fatal("reset left source behind", e, len(files))
	}
}
