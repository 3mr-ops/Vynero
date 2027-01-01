package app

import (
	"image/color"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"vinyl/internal/spotify"
)

func TestPortraitQuickArtBorrowsExactCachedSource(t *testing.T) {
	// Synthetic images only; the HTTP transport never makes an external call.
	source := testArtPrefix + "b273" + testArtID
	other := testArtPrefix + "b273" + "0123456789abcdef01234567"
	small := nowPlayingFixtureJPEG(t, 96, color.RGBA{20, 180, 210, 255})
	regular := nowPlayingFixtureJPEG(t, 640, color.RGBA{20, 180, 210, 255})
	old := spotify.Client
	defer func() { spotify.Client = old }()
	release := make(chan struct{})
	var releaseOnce sync.Once
	defer releaseOnce.Do(func() { close(release) })
	var masters atomic.Int32
	spotify.Client = &http.Client{Transport: artRoundTrip(func(req *http.Request) (*http.Response, error) {
		if strings.Contains(req.URL.Path, "000082c1") {
			masters.Add(1)
		}
		<-release
		return nowPlayingFixtureResponse(regular), nil
	})}
	a := newTestApp()
	posted := make(chan func(), 4)
	a.art = newArtCache(func(f func()) { posted <- f })
	bmp, img, err := decodeArt(small, 96)
	if err != nil {
		t.Fatal(err)
	}
	pal := paletteOf(img)
	thumb := &artwork{bmp: bmp, pal: &pal, tint: pal.c1}
	a.art.art[regularCoverRequest(source, 96)] = thumb
	if got := a.portraitNowPlayingCover(source, 336); got != thumb {
		t.Fatalf("current cached small art not shown: %p", got)
	}
	if a.art.original.source != "" || masters.Load() != 0 {
		t.Fatal("compact portrait requested a full master")
	}
	if got := a.portraitNowPlayingCover(other, 336); got != nil {
		t.Fatal("borrowed another track's artwork")
	}
	// Let both fixture downloads finish before restoring the transport.
	releaseOnce.Do(func() { close(release) })
	deadline := time.After(4 * time.Second)
	for i := 0; i < 2; i++ {
		select {
		case f := <-posted:
			f()
		case <-deadline:
			t.Fatal("fixture upgrade did not settle")
		}
	}
	got := a.portraitNowPlayingCover(source, 336)
	if got == nil || got == thumb {
		t.Fatal("640px upgrade never replaced cached preview")
	}
	if w, h := got.bmp.Size(); w != 640 || h != 640 {
		t.Fatalf("incorrect upgraded resolution %dx%d", w, h)
	}
}
