package app

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/localmeta"
)

func TestLocalArtworkFramingInActualDetailsDialog(t *testing.T) {
	testLanguage(t, "en")
	a := newTestApp()
	dir := t.TempDir()
	path := filepath.Join(dir, "fixture.wav")
	if err := os.WriteFile(path, fixturePreviewWAV(3), 0600); err != nil {
		t.Fatal(err)
	}
	a.localMeta = localmeta.NewStore(dir)
	song, err := a.localMeta.Read(path)
	if err != nil {
		t.Fatal(err)
	}
	a.localFiles.songs = []localSong{{id: 1, path: path, meta: song, name: "Local fixture"}}
	posted := make(chan func(), 4)
	a.localFiles.post = func(f func()) { posted <- f }
	wait := func() {
		t.Helper()
		select {
		case f := <-posted:
			f()
		case <-time.After(5 * time.Second):
			t.Fatal("editor worker timed out")
		}
	}
	a.openLocalDetails("local:1")
	im := image.NewNRGBA(image.Rect(0, 0, 180, 60))
	for y := 0; y < 60; y++ {
		for x := 0; x < 180; x++ {
			c := color.NRGBA{0, 230, 0, 255}
			if x < 60 {
				c = color.NRGBA{230, 0, 0, 255}
			}
			if x >= 120 {
				c = color.NRGBA{0, 0, 230, 255}
			}
			im.SetNRGBA(x, y, c)
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, im); err != nil {
		t.Fatal(err)
	}
	a.loadLocalCoverForEditing(func() ([]byte, localmeta.PictureFrame, error) { return b.Bytes(), localmeta.CenterFrame(), nil })
	wait()
	v := ui.NewTester(a.localDetailsDialog, 900, 740)
	v.Frame()
	v.Advance(time.Second)
	v.Frame()
	r, ok := v.Find("Artwork framing preview")
	if !ok {
		t.Fatal("no crop preview")
	}
	cx, cy := r.X+r.W*.5, r.Y+r.H*.5
	current := func() color.RGBA { return v.Image().RGBAAt(int(cx), int(cy)) }
	if c := current(); c.G < 170 || c.R > 60 || c.B > 60 {
		t.Fatal("not centered on green in rendered preview", c, r)
	}
	v.Press(cx, cy)
	v.Move(cx-r.W*.8, cy)
	v.Frame()
	v.Release(cx-r.W*.8, cy)
	v.Frame()
	if a.localDetails.crop.pose.X <= .5 {
		t.Fatal("drag did not reposition the actual editor", a.localDetails.crop.pose)
	}
	// Move the rest of the way to the edge. Repeated dragging clamps there.
	v.Press(cx, cy)
	v.Move(cx-r.W*.8, cy)
	v.Frame()
	v.Release(cx-r.W*.8, cy)
	v.Frame()
	if c := current(); c.B < 170 || c.G > 60 {
		t.Fatal("right side not painted", c)
	}
	click(t, v, "Use this crop")
	staged := a.localDetails.art.Framed
	if staged == nil {
		t.Fatal("no staged crop")
	}
	if _, err := os.Stat(filepath.Join(dir, "local-track-overrides-v1")); !os.IsNotExist(err) {
		t.Fatal("crop wrote to disk before Save", err)
	}
	v.Frame()
	click(t, v, "Frame artwork")
	v.Frame()
	click(t, v, "Fit whole picture")
	v.Frame()
	if a.localDetails.crop.pose.Zoom >= 1 {
		t.Fatal("fit did not zoom out")
	}
	click(t, v, "Cancel")
	if a.localDetails.art.Framed != staged {
		t.Fatal("cancel changed pending crop")
	}
	v.Frame()
	click(t, v, "Save local details")
	wait()
	v.Frame()
	m, err := a.localMeta.Read(path)
	if err != nil || !m.CustomArtwork {
		t.Fatal("crop not saved", err)
	}
	src := a.localTrack(a.localFiles.songs[0]).Album.PicURL
	if !localMediaArtSource(src) || a.art.localReaders[src] == nil {
		t.Fatal("missing shared player/library art source", src)
	}
	read, err := a.art.localReaders[src]()
	if err != nil || !bytes.Equal(read, m.Artwork) {
		t.Fatal("visualizers do not receive saved crop", err)
	}
	got, _, err := image.Decode(bytes.NewReader(read))
	if err != nil {
		t.Fatal(err)
	}
	c := color.NRGBAModel.Convert(got.At(got.Bounds().Dx()/2, got.Bounds().Dy()/2)).(color.NRGBA)
	if c.B < 170 || c.G > 60 {
		t.Fatal("saved different part than live preview", c)
	}
	click(t, v, "Frame artwork")
	wait()
	if a.localDetails.crop == nil || a.localDetails.crop.pose != staged.Frame {
		t.Fatal("saved crop didn't reopen")
	}
}
