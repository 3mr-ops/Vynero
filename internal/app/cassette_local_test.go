package app

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/localmeta"
	"vinyl/internal/spotify"
)

func cassetteFixturePNG(t *testing.T, fill color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	draw.Draw(img, img.Bounds(), image.NewUniform(fill), image.Point{}, draw.Src)
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// A generated PCM file with an ID3v2.3 attached picture in its RIFF metadata.
func cassetteFixtureWAV(pic []byte) []byte {
	wav := fixturePreviewWAV(1)
	if len(pic) == 0 {
		return wav
	}
	data := append([]byte("\x00image/png\x00\x03\x00"), pic...)
	frame := append([]byte("APIC"), binary.BigEndian.AppendUint32(nil, uint32(len(data)))...)
	frame = append(frame, 0, 0)
	frame = append(frame, data...)
	n := len(frame)
	tag := []byte{'I', 'D', '3', 3, 0, 0, byte(n>>21) & 127, byte(n>>14) & 127, byte(n>>7) & 127, byte(n) & 127}
	tag = append(tag, frame...)
	wav = append(wav, "id3 "...)
	wav = binary.LittleEndian.AppendUint32(wav, uint32(len(tag)))
	wav = append(wav, tag...)
	if len(tag)%2 != 0 {
		wav = append(wav, 0)
	}
	binary.LittleEndian.PutUint32(wav[4:8], uint32(len(wav)-8))
	return wav
}

// The physical tape used local cover pixels on the label but queried a
// separate streaming session when painting its shell and printed metadata.
func TestCassetteFollowsSelectedLocalArtworkAndMetadata(t *testing.T) {
	testLanguage(t, "en")
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.LyricsVisualizer = "cassette"
	a.npPane, a.nowPlaying = paneLyrics, true
	a.pl.Cue([]spotify.Track{{ID: "retained", Name: "Retained streaming title", Duration: 120000}})
	a.localMeta = localmeta.NewStore(t.TempDir())
	dir := t.TempDir()
	path := filepath.Join(dir, "Embedded red.wav")
	other := filepath.Join(dir, "No cover.wav")
	override := filepath.Join(dir, "green.png")
	write := func(p string, b []byte) {
		t.Helper()
		if err := os.WriteFile(p, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(path, cassetteFixtureWAV(cassetteFixturePNG(t, color.RGBA{230, 25, 20, 255})))
	write(other, cassetteFixtureWAV(nil))
	write(override, cassetteFixturePNG(t, color.RGBA{25, 230, 25, 255}))
	q := &a.localFiles
	q.initialize(.5)
	defer q.close()
	q.active, q.gen, q.current, q.playing = true, 1, 0, true
	q.songs = []localSong{{id: 1, path: path, name: "Embedded red", duration: 1}, {id: 2, path: other, name: "No cover", duration: 1}}
	red, err := a.localMeta.Read(path)
	if err != nil || len(red.Artwork) == 0 {
		t.Fatalf("fixture embedded artwork: %v", err)
	}
	a.applyLocalDetails(1, path, red, a.localMeta)
	plain, err := a.localMeta.Read(other)
	if err != nil {
		t.Fatal(err)
	}
	a.applyLocalDetails(2, other, plain, a.localMeta)
	posted := make(chan func(), 16)
	a.art.post = func(f func()) { posted <- f }
	const viewport, side = 360, 300
	v := ui.NewTesterWith(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		tr := a.playbackPlayer().Current()
		ui.Box(c).Fill().Center().Background(ui.Hex("#080808")).Children(func() { a.npCover(c, tr, a.nowPlayingCover(a.trackArtworkSource(tr)), side) })
	}, viewport, viewport, ui.TesterOptions{Dark: true, Preferences: ui.Preferences{ReduceMotion: true}, Now: time.Unix(700, 0)})
	frame := func() color.RGBA {
		t.Helper()
		v.Frame()
		for len(a.art.busy) > 0 {
			select {
			case f := <-posted:
				f()
			case <-time.After(5 * time.Second):
				t.Fatal("local cover decode did not finish")
			}
		}
		v.Frame()
		v.Advance(650 * time.Millisecond)
		v.Frame()
		// In the molded shell below the label, not a sampled cover pixel.
		return v.Image().RGBAAt(viewport/2, viewport/2+68)
	}
	first := frame()
	if int(first.R) < int(first.G)+55 || int(first.R) < int(first.B)+55 {
		t.Fatalf("embedded red cover not tinting shell: %v", first)
	}
	if _, ok := v.Find("Embedded red"); !ok {
		t.Fatal("cassette not labeled with local title")
	}
	if _, ok := v.Find("Retained streaming title"); ok {
		t.Fatal("streaming title leaked into cassette")
	}
	saveTestFrame(t, v, "Cassette-local-embedded-red.png")
	green, err := a.localMeta.Save(path, red.Key, localmeta.Details{Title: "Edited local title", Artist: "Local artist"}, localmeta.ArtworkEdit{Path: override})
	if err != nil {
		t.Fatal(err)
	}
	a.applyLocalDetails(1, path, green, a.localMeta)
	edited := frame()
	if int(edited.G) < int(edited.R)+55 || int(edited.G) < int(edited.B)+55 {
		t.Fatalf("new local artwork not tinting shell: %v (before %v)", edited, first)
	}
	if _, ok := v.Find("Edited local title"); !ok {
		t.Fatal("edited title did not update on cassette")
	}
	saveTestFrame(t, v, "Cassette-local-edited-green.png")
	q.current = 1
	bare := frame()
	if int(bare.R) < int(bare.B)+27 || int(bare.G) < int(bare.B)+14 {
		t.Fatalf("coverless track lost the original shell or carried stale color: %v", bare)
	}
	if _, ok := v.Find("No cover"); !ok {
		t.Fatal("cassette without artwork lacks the local title")
	}
	saveTestFrame(t, v, "Cassette-local-no-art.png")
	if a.pl.Current().ID != "retained" {
		t.Fatal("local presentation modified streaming session")
	}
	t.Logf("real shell samples embedded=%v override=%v no-cover=%v", first, edited, bare)
}
