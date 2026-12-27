package app

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/l10n"
	"vinyl/internal/spotify"
)

func customAlbumFixturePNG(t *testing.T, fill color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 900, 900))
	draw.Draw(img, img.Bounds(), image.NewUniform(fill), image.Point{}, draw.Src)
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func customArtWait(t *testing.T, view *ui.Tester, posted <-chan func(), ready func() bool) {
	t.Helper()
	deadline := time.After(8 * time.Second)
	for !ready() {
		select {
		case fn := <-posted:
			fn()
			if view != nil {
				view.Frame()
			}
		case <-deadline:
			t.Fatal("local artwork not ready")
		}
	}
}

// Previously only the album page used custom cover art. Choose a real
// fixture file from its menu, open the real dock, and exercise the shared
// Now Playing image, physical CD and both carousel neighbor directions.
// Replacing/resetting the picture must also invalidate retained cover prints.
func TestAlbumCustomArtActualPlaybackVisualizers(t *testing.T) {
	testLanguage(t, "en")
	a, q := carouselFixture(false)
	albumURI := "spotify:album:customfixturealbum"
	otherURI := "spotify:album:otherfixturealbum"
	for i := range q {
		album := otherURI
		if i >= 2 && i <= 4 {
			album = albumURI
		}
		q[i].Album.ID = album
		a.pl.Queue()[i].Album.ID = album
	}
	// A second release can even share its original artwork URL. Matching
	// by that URL instead of album URI would wrongly replace this one too.
	a.pl.Current().Album.ID = albumURI // Jump keeps a separate current recording copy.
	q[5].Album.PicURL = q[3].Album.PicURL
	a.pl.Queue()[5].Album.PicURL = q[5].Album.PicURL
	album := &spotify.Playlist{ID: albumURI, Name: "Custom cover fixture", CoverURL: q[3].Album.PicURL, Tracks: q[2:5]}
	a.playlists[albumURI] = album
	a.route = route{page: pagePlaylist, playlist: albumURI}
	a.settings.path = appearanceTestPath(t)
	a.settings.OnboardingTourCompleted = true
	a.settings.LyricsTheme = "dark"
	a.settings.LyricsVisualizer = "album"
	a.nowPlaying, a.npOpen = false, false
	a.npPane = paneLyrics
	posted := make(chan func(), 256)
	a.art.post = func(fn func()) { posted <- fn }
	oldKeep := keepArtPixels
	keepArtPixels = true
	t.Cleanup(func() { keepArtPixels = oldKeep })

	picture := customAlbumFixturePNG(t, color.RGBA{248, 6, 249, 255})
	path := filepath.Join(t.TempDir(), "local-cover.png")
	if err := os.WriteFile(path, picture, 0600); err != nil {
		t.Fatal(err)
	}
	oldPicker := requestAppearancePicture
	t.Cleanup(func() { requestAppearancePicture = oldPicker })
	requestAppearancePicture = func(_ *app, got func([]byte, *ui.Bitmap, error)) {
		b, err := normalizeChosenPicture(path)
		if err != nil {
			t.Fatal(err)
		}
		thumb, _, err := decodeArt(b, 160)
		got(b, thumb, err)
	}

	v := ui.NewTesterWith(a.view, 1200, 780, ui.TesterOptions{Dark: true, RefreshHz: 6, Now: time.Unix(1000, 0), Preferences: ui.Preferences{ReduceMotion: true}})
	v.Frame()
	chooseAlbumItem(t, v, l10n.T("Customize appearance"))
	v.Advance(300 * time.Millisecond)
	for _, action := range []string{"Choose picture", "Save [2]"} {
		v.Frame()
		n, ok := v.AccessByRole(ui.RoleButton, l10n.T(action))
		if !ok {
			t.Fatalf("appearance button unavailable: %s", action)
		}
		v.ClickAt(n.Bounds.X+n.Bounds.W/2, n.Bounds.Y+n.Bounds.H/2)
		v.Frame()
	}
	src := a.appearanceArt(albumURI, album.CoverURL)
	if !strings.HasPrefix(src, appearancePrefix) {
		t.Fatal("album menu failed to save a real custom image")
	}
	assertRaw := func() {
		t.Helper()
		for i, track := range a.pl.Queue() {
			if track.Album != q[i].Album || track.ID != q[i].ID || track.UID != q[i].UID {
				t.Fatalf("presentation changed real queue metadata at %d: %+v", i, track)
			}
		}
		if album.CoverURL != q[3].Album.PicURL {
			t.Fatal("provider album metadata changed")
		}
	}
	assertRaw()
	click(t, v, l10n.T("Open Now Playing"))
	v.Advance(npSettle + time.Millisecond)
	v.Frame()
	if !a.nowPlaying {
		t.Fatal("actual Now Playing dock did not open")
	}
	customArtWait(t, v, posted, func() bool {
		return a.art.original.source == src && bitmap(a.art.original.cover) != nil && a.npArt == a.art.original.cover
	})
	master := a.art.original.cover
	if !master.highResolution || master.backdrop == nil || master.matrixSource == nil || master.pal == nil {
		t.Fatal("local cover did not supply the actual high-resolution and backdrop artwork")
	}
	if w, h := master.bmp.Size(); w != 900 || h != 900 {
		t.Fatalf("unexpected local picture resolution: %dx%d", w, h)
	}
	marker := func() {
		t.Helper()
		img := v.Image()
		n := 0
		for y := 100; y < 650; y += 3 {
			for x := 100; x < 1100; x += 3 {
				p := img.RGBAAt(x, y)
				if p.R > 210 && p.B > 210 && p.G < 45 {
					n++
				}
			}
		}
		if n < 100 {
			t.Fatalf("visualizer pixels never showed the actual imported cover: marker %d", n)
		}
	}
	marker()
	for _, mode := range []string{"turntable", "cassette", "disc", "spectrum", "artwork-wash", deepGlassMode, materialDeckMode, etchedDeckMode} {
		a.settings.LyricsVisualizer = mode
		v.Frame()
		if a.npArt != master || a.npArtSource != src {
			t.Fatalf("%s discarded the custom album picture", mode)
		}
	}

	a.settings.LyricsVisualizer, a.npPane = jewelCaseMode, paneQueue
	v.Frame()
	if !a.jewelCaseActive(1200, 780) || a.npArt != master {
		t.Fatal("physical CD did not reuse the customized current disc")
	}
	marker()
	var stack jewelStack
	stackView := ui.NewTesterWith(func(c *ui.Context) { stack = a.jewelStackCovers(c, a.pl.Current(), 320) }, 800, 600, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	stackView.Frame()
	wantStack := [4]string{src, q[1].Album.PicURL, src, q[5].Album.PicURL}
	if stack.urls != wantStack || stack.bitmaps[0] == nil || stack.bitmaps[2] == nil {
		t.Fatalf("CD neighbor artwork did not resolve by true album URI: %v", stack.urls)
	}
	if stack.bitmaps[0] != stack.bitmaps[2] {
		t.Fatal("same-album neighboring cases did not share the same custom print")
	}

	a.settings.LyricsVisualizer, a.npPane = coverCarouselMode, paneCarousel
	v.Frame()
	memo := func(i int) *carouselSeen {
		m := a.coverCarousel.memory
		if m == nil {
			return nil
		}
		for k := range m.seen {
			s := &m.seen[k]
			if s.epoch == m.epoch && s.occurrence == carouselOccurrenceOf(&q[i]) {
				return s
			}
		}
		return nil
	}
	customArtWait(t, v, posted, func() bool {
		prev, next := memo(2), memo(4)
		return prev != nil && next != nil && prev.bmp != nil && next.bmp != nil && prev.source == src && next.source == src
	})
	if sibling := memo(5); sibling == nil || sibling.source != q[5].Album.PicURL || sibling.bmp == nil {
		t.Fatal("carousel incorrectly used a customized cover on an unrelated album")
	}
	marker()
	click(t, v, l10n.T("Next"))
	v.Frame()
	if cur := a.pl.Current(); cur == nil || cur.ID != q[4].ID || a.npArt != master {
		t.Fatal("a real Next within the same album did not keep its customized image")
	}
	assertRaw()

	// An edit/reset may commit while the scene is still retained. A fresh
	// content-addressed source must displace all three prints and their memo.
	key := appearanceKey(a.profile.UserID, albumURI)
	replacement := customAlbumFixturePNG(t, color.RGBA{12, 243, 190, 255})
	if err := a.saveAppearance(key, collectionAppearance{}, replacement); err != nil {
		t.Fatal(err)
	}
	newSource := a.trackArtworkSource(a.pl.Current())
	if newSource == src || !localAppearanceSource(newSource) {
		t.Fatal("replacement did not change the art identity")
	}
	v.Frame()
	customArtWait(t, v, posted, func() bool {
		previous := memo(3)
		return a.art.original.source == newSource && a.npArt == a.art.original.cover && bitmap(a.npArt) != nil &&
			previous != nil && previous.source == newSource && previous.bmp != nil
	})
	if a.npArt == master || memo(3).bmp == master.bmp {
		t.Fatal("replacement kept the previous image")
	}
	if err := a.saveAppearance(key, collectionAppearance{}, nil); err != nil {
		t.Fatal(err)
	}
	v.Frame()
	if a.npArtSource != q[4].Album.PicURL || a.trackArtworkSource(a.pl.Current()) != q[4].Album.PicURL ||
		memo(3) == nil || memo(3).source != q[3].Album.PicURL || memo(3).bmp != a.art.art[regularCoverRequest(q[3].Album.PicURL, 640)].bmp {
		t.Fatal("reset did not return the live/current/incoming view to the provider picture")
	}
	assertRaw()
}

// Reading a deleted previous file may complete after the user reimports
// identical bytes. That result must not poison the newly saved local image.
func TestAlbumCustomArtReimportInvalidatesPendingFailure(t *testing.T) {
	a := newTestApp()
	a.settings.path = appearanceTestPath(t)
	album := "spotify:album:sourcefixture"
	tr := spotify.Track{ID: "source-track", Album: spotify.Album{ID: album, PicURL: "fixture:public-original"}}
	key := appearanceKey(a.profile.UserID, album)
	picture := customAlbumFixturePNG(t, color.RGBA{210, 62, 33, 255})
	if err := a.saveAppearance(key, collectionAppearance{}, picture); err != nil {
		t.Fatal(err)
	}
	src := a.trackArtworkSource(&tr)
	if !localAppearanceSource(src) {
		t.Fatal("missing override")
	}
	c := a.art
	posted := make(chan func(), 8)
	c.post = func(fn func()) { posted <- fn }
	id := a.appearanceFor(album).Picture
	if err := os.Remove(filepath.Join(appearanceDir(a.settings.path), id+".img")); err != nil {
		t.Fatal(err)
	}
	c.getCover(src, 120, false)
	c.nowPlayingOriginal(src)
	// Ensure both obsolete reads really finished before the file is restored.
	oldResults := [2]func(){}
	for i := range oldResults {
		select {
		case oldResults[i] = <-posted:
		case <-time.After(4 * time.Second):
			t.Fatal("old local read did not return")
		}
	}
	if err := a.saveAppearance(key, collectionAppearance{}, picture); err != nil {
		t.Fatal(err)
	}
	for _, fn := range oldResults {
		fn()
	}
	if c.badAppearances[src] || a.trackArtworkSource(&tr) != src {
		t.Fatal("obsolete read marked the restored image invalid")
	}
	c.getCover(src, 120, false)
	c.nowPlayingOriginal(src)
	customArtWait(t, nil, posted, func() bool {
		return bitmap(c.original.cover) != nil && bitmap(c.art[regularCoverRequest(src, 120)]) != nil
	})
	if c.original.cover.backdrop == nil {
		t.Fatal("restored local cover did not load at full resolution")
	}
	a.profile.UserID = "another-account"
	if a.trackArtworkSource(&tr) != tr.Album.PicURL {
		t.Fatal("custom artwork leaked into another account")
	}
	a.profile.UserID = "listener"
	ep := tr
	ep.Episode = true
	if a.trackArtworkSource(&ep) != ep.Album.PicURL {
		t.Fatal("a non-album episode borrowed a custom album picture")
	}
}
