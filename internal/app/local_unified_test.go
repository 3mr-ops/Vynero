package app

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/localmeta"
	"vinyl/internal/spotify"
)

func localTestArt(t *testing.T, dir string) string {
	t.Helper()
	path := filepath.Join(dir, "cover.png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	im := image.NewRGBA(image.Rect(0, 0, 320, 320))
	for y := 0; y < 320; y++ {
		for x := 0; x < 320; x++ {
			c := color.RGBA{R: uint8(35 + x/3), G: uint8(45 + y/3), B: 150, A: 255}
			if (x-160)*(x-160)+(y-160)*(y-160) < 95*95 {
				c = color.RGBA{R: 220, G: 95, B: 72, A: 255}
			}
			if x > 145 && x < 175 {
				c = color.RGBA{R: 245, G: 210, B: 130, A: 255}
			}
			im.SetRGBA(x, y, c)
		}
	}
	if err = png.Encode(f, im); err != nil {
		t.Fatal(err)
	}
	f.Close()
	return path
}

// The real local source is presented by the existing dock, CD/Carousel and
// queue controls, without replacing the separately retained provider session.
func TestUnifiedLocalPlaybackAndDetails(t *testing.T) {
	testLanguage(t, "en")
	was := crossfadeHere
	crossfadeHere = true
	defer func() { crossfadeHere = was }()
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]spotify.Track{{ID: "provider-original", Name: "Provider session kept", Duration: 180000}})
	dir := t.TempDir()
	profile := filepath.Join(dir, "profile")
	if err := os.Mkdir(profile, 0700); err != nil {
		t.Fatal(err)
	}
	a.localMeta = localmeta.NewStore(profile)
	q := &a.localFiles
	defer q.close()
	q.initialize(.5)
	q.active, q.playing = true, true
	q.gen = 1
	q.current = 0
	q.duration = 3
	q.position = 1
	q.observed = time.Now()
	transport := &localFixtureTransport{files: map[int]*os.File{}, clips: map[int][]byte{}}
	q.transport = transport
	art := localTestArt(t, dir)
	for i, title := range []string{"Local Demo One", "Local Demo Two"} {
		path := filepath.Join(dir, title+".wav")
		if err := os.WriteFile(path, fixturePreviewWAV(3), 0600); err != nil {
			t.Fatal(err)
		}
		m, err := a.localMeta.Read(path)
		if err != nil {
			t.Fatal(err)
		}
		d := localmeta.Details{Title: title, Artist: "Original Fixture", Album: "Local Album", AlbumArtist: "Original Fixture", Composer: "Composer A"}
		m, err = a.localMeta.Save(path, m.Key, d, localmeta.ArtworkEdit{Path: art})
		if err != nil {
			t.Fatal(err)
		}
		q.songs = append(q.songs, localSong{id: i + 1, path: path, name: title, duration: 3})
		a.applyLocalDetails(i+1, path, m, a.localMeta)
	}
	if p := a.playbackPlayer(); p == a.pl || p.Current().Name != "Local Demo One" || p.Current().URI() != "vynero:local:local:1" || p.Current().URL() != "" {
		t.Fatalf("bad local projection %+v", p.Current())
	}
	if a.pl.Current().ID != "provider-original" {
		t.Fatal("provider session replaced")
	}
	// Seed the same bounded art loader's actual decoded user-selected fixture
	// into the test cache (headless fixtures don't dispatch async app redraws).
	for _, s := range q.songs {
		read := a.art.localReaders[s.artSource]
		if read == nil {
			t.Fatal("local image not registered")
		}
		for _, size := range []int{64, 96, 128, 192, 640, 1400} {
			key := spotify.Sized(s.artSource, size)
			bmp, img, err := localArtDecode(read, key)
			if err != nil {
				t.Fatal(err)
			}
			pal := paletteOf(img)
			cover := &artwork{bmp: bmp, backdrop: ui.NewBitmap(blurImage(img)), matrixSource: shrink(img, 112), tint: pal.c1, pal: &pal, used: time.Now()}
			a.art.store(key+"#backdrop", cover)
		}
	}
	a.open(route{page: pageLocalFiles})
	v := ui.NewTester(a.view, 1500, 1000)
	v.Frame()
	v.Advance(time.Second)
	v.Frame()
	if _, ok := v.Find("Open Now Playing"); !ok {
		t.Fatal("standard dock absent")
	}
	saveTestFrame(t, v, "Unified-local-library.png")
	// The actual standard dock opens the actual Now Playing surface.
	click(t, v, "Open Now Playing")
	v.Advance(time.Second)
	v.Frame()
	if !a.nowPlaying {
		t.Fatal("standard dock did not open Now Playing")
	}
	a.settings.LyricsVisualizer = jewelCaseMode
	v.Frame()
	v.Advance(time.Second)
	v.Frame()
	tr := a.playbackPlayer().Current()
	if !a.jewelCaseActive(1500, 1000) || len(a.jewelBook(tr).tracks) == 0 {
		t.Fatal("local CD Case not active")
	}
	saveTestFrame(t, v, "Unified-local-CD-case.png")
	a.settings.LyricsVisualizer = coverCarouselMode
	v.Frame()
	v.Advance(time.Second)
	v.Frame()
	if !a.coverCarouselActive(1500, 1000) {
		t.Fatal("local carousel not active")
	}
	saveTestFrame(t, v, "Unified-local-carousel.png")
	a.npPane = paneQueue
	v.Frame()
	v.Advance(time.Second)
	v.Frame()
	saveTestFrame(t, v, "Unified-local-now-playing-queue.png")
	// Transport routes to local backend, not provider.
	a.playbackPlayer().Seek(2 * time.Second)
	if q.position != 2 || a.pl.Current().ID != "provider-original" || a.pl.Position() != 0 {
		t.Fatal("seek modified provider session")
	}
	// Editing calls the real profile store and keeps original audio intact.
	a.nowPlaying = false
	a.openLocalDetails("local:1")
	v.Frame()
	v.Advance(time.Second)
	v.Frame()
	if !a.localDetails.open || a.localDetails.draft.Title != "Local Demo One" {
		t.Fatal("details dialog did not open")
	}
	a.localDetails.draft.Title = "Edited local title"
	a.localDetails.draft.Artist = "Edited artist"
	a.localDetails.draft.FeaturedArtists = []string{"Featured guest", "ضيف"}
	a.localDetails.draft.Credits = []localmeta.Credit{{Role: "Producer", Name: "User-provided credit"}}
	posted := make(chan func(), 4)
	q.post = func(f func()) { posted <- f }
	click(t, v, "Save local details")
	select {
	case done := <-posted:
		done()
		v.Frame()
	case <-time.After(5 * time.Second):
		t.Fatal("save did not complete")
	}
	m, err := a.localMeta.Read(q.songs[0].path)
	if err != nil || m.Title != "Edited local title" || m.Artist != "Edited artist" || len(m.FeaturedArtists) != 2 || len(m.Credits) != 1 {
		t.Fatalf("override not persisted: %+v %v", m, err)
	}
	if a.playbackPlayer().Current().Name != "Edited local title" || a.playbackPlayer().Current().ArtistNames() != "Edited artist, Featured guest, ضيف" || a.pl.Current().ID != "provider-original" {
		t.Fatal("display override did not update only local source")
	}
	saveTestFrame(t, v, "Unified-local-details.png")
	a.leaveLocalPresentation()
	if a.playbackPlayer() != a.pl || a.pl.Current().ID != "provider-original" {
		t.Fatal("streaming session not restored")
	}
}
