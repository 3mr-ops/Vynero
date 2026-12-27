package app

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/spotify"
)

func recoveryPNG(t *testing.T, side int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, memberCoverPixels(side, color.RGBA{R: 30, G: 70, B: 110, A: 255})); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// A failed cover that remains visible must retry after a paced deadline,
// and a success must replace the negative cache without restarting the app.
func TestArtworkRecoversVisibleFailure(t *testing.T) {
	posted := make(chan func(), 16)
	c := newArtCache(func(fn func()) { posted <- fn })
	now := time.Now()
	c.now = func() time.Time { return now }
	defer func() {
		if c.retryWake != nil {
			c.retryWake.Stop()
		}
	}()
	wait := func() {
		t.Helper()
		select {
		case fn := <-posted:
			fn()
		case <-time.After(5 * time.Second):
			t.Fatal("load didn't finish")
		}
	}
	attempts := 0
	loader := func(_, _, _ string) (*ui.Bitmap, image.Image, error) {
		attempts++
		if attempts <= 2 {
			return nil, nil, errors.New("temporary CDN failure")
		}
		im := memberCoverPixels(40, color.RGBA{R: 255, A: 255})
		return ui.NewBitmap(im), im, nil
	}
	source := "https://i.scdn.co/image/retry-fixture"
	get := func() *artwork { return c.getWithLoader(source, false, source, loader, "") }
	get()
	wait()
	if a := get(); a == nil || !a.failed || a.retryAt.Sub(now) != 5*time.Second || c.retryWake == nil {
		t.Fatal("failure did not schedule recovery")
	}
	for range 100 {
		get()
	}
	if attempts != 1 || len(c.busy) != 0 {
		t.Fatal("retry storm")
	}
	now = now.Add(5 * time.Second)
	get()
	wait()
	if a := get(); a == nil || a.retryAt.Sub(now) != 15*time.Second {
		t.Fatal("retry was not backed off")
	}
	now = now.Add(15 * time.Second)
	get()
	wait()
	if a := get(); a == nil || a.failed || a.bmp == nil || attempts != 3 {
		t.Fatal("cover did not recover")
	}
}

// Decode failures on old disk bytes are repaired, and invalid HTTP 200
// payloads are never stored as if they were immutable album artwork.
func TestArtworkRepairsCorruptDiskCover(t *testing.T) {
	dir := t.TempDir()
	source := "https://i.scdn.co/image/recovery-disk"
	path := coverFile(dir, source)
	if err := os.WriteFile(path, []byte("old invalid bytes"), 0600); err != nil {
		t.Fatal(err)
	}
	good := recoveryPNG(t, 80)
	payload := []byte("not an image")
	calls := 0
	old := spotify.Client
	spotify.Client = &http.Client{Transport: artRoundTrip(func(r *http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(payload)), Header: make(http.Header)}, nil
	})}
	defer func() { spotify.Client = old }()
	if _, _, err := loadArt(dir, spotify.Sized(source, 80), source); err == nil {
		t.Fatal("accepted invalid HTTP image")
	}
	if b, _ := os.ReadFile(path); string(b) != "old invalid bytes" {
		t.Fatal("invalid response overwrote disk")
	}
	payload = good
	if b, _, err := loadArt(dir, spotify.Sized(source, 80), source); err != nil || b == nil {
		t.Fatalf("couldn't repair corrupt disk: %v", err)
	}
	if b, _ := os.ReadFile(path); !bytes.Equal(b, good) {
		t.Fatal("valid replacement was not stored")
	}
	if _, _, err := loadArt(dir, spotify.Sized(source, 80), source); err != nil || calls != 2 {
		t.Fatalf("cache did not recover, calls=%d err=%v", calls, err)
	}
}

// A larger request may fail although a sidebar rendition of that exact
// album is cached. Use the existing pixels, never another album or URL.
func TestArtworkFallsBackToCachedSidebarRendition(t *testing.T) {
	dir := t.TempDir()
	source := "https://i.scdn.co/image/ab67616d0000b273112233445566778899001122"
	low, _, _ := strings.Cut(spotify.Sized(source, 48), "#")
	if err := os.WriteFile(coverFile(dir, low), recoveryPNG(t, 48), 0600); err != nil {
		t.Fatal(err)
	}
	calls := 0
	old := spotify.Client
	spotify.Client = &http.Client{Transport: artRoundTrip(func(r *http.Request) (*http.Response, error) { calls++; return nil, errors.New("network offline") })}
	defer func() { spotify.Client = old }()
	b, _, err := loadArt(dir, spotify.Sized(source, 300), source)
	if err != nil || b == nil {
		t.Fatalf("cached sidebar wasn't reused: %v", err)
	}
	if w, h := b.Size(); w != 48 || h != 48 {
		t.Fatalf("unexpected cached size %dx%d", w, h)
	}
	if calls != 2 {
		t.Fatalf("fallback triggered extra network requests: %d", calls)
	}
}

// Hundreds of playlists produce only visible thumbnail requests, and
// slow sidebar covers cannot block the active playlist artwork workers.
func TestLargeLibraryArtworkDoesNotStarvePlaylist(t *testing.T) {
	a := sidebarTestFixture("en")
	a.mine = nil
	for i := range 650 {
		a.mine = append(a.mine, spotify.Playlist{ID: fmt.Sprintf("spotify:playlist:fixture-%d", i), Name: fmt.Sprintf("Playlist %d", i), CoverURL: fmt.Sprintf("https://i.scdn.co/image/sidebar-%d", i)})
	}
	const pid = "spotify:playlist:main-fixture"
	pl := &spotify.Playlist{ID: pid, Name: "Focused playlist", CoverURL: "https://i.scdn.co/image/main-header"}
	for i := range 172 {
		pl.Tracks = append(pl.Tracks, spotify.Track{ID: fmt.Sprint(i), Name: fmt.Sprintf("Track %d", i), Album: spotify.Album{PicURL: fmt.Sprintf("https://i.scdn.co/image/main-track-%d", i)}})
	}
	a.playlists[pid] = pl
	a.route = route{page: pagePlaylist, playlist: pid}
	posted := make(chan func(), 1024)
	a.art = newArtCache(func(fn func()) { posted <- fn })
	release := make(chan struct{})
	requests := make(chan string, 1024)
	good := recoveryPNG(t, 64)
	old := spotify.Client
	spotify.Client = &http.Client{Transport: artRoundTrip(func(r *http.Request) (*http.Response, error) {
		requests <- r.URL.Path
		<-release
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(good)), Header: make(http.Header)}, nil
	})}
	closed := false
	defer func() {
		if !closed {
			close(release)
		}
		spotify.Client = old
	}()
	tt := ui.NewTester(a.view, 1200, 820)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	for range 5 {
		tt.Frame()
	}
	if a.art.sidebarBusy > 2 {
		t.Fatalf("sidebar consumed %d workers", a.art.sidebarBusy)
	}
	if len(a.art.busy) < 3 {
		t.Fatalf("focused playlist did not get workers: %v", a.art.busy)
	}
	for key := range a.art.busy {
		if strings.Contains(key, "sidebar-649") {
			t.Fatal("offscreen sidebar request")
		}
	}
	close(release)
	closed = true
	for i := 0; i < 20; i++ {
		for len(posted) > 0 {
			(<-posted)()
		}
		tt.Frame()
		if len(a.art.busy) > 0 {
			select {
			case fn := <-posted:
				fn()
			case <-time.After(2 * time.Second):
				t.Fatal("art workers did not finish")
			}
		}
	}
	for len(a.art.busy) > 0 {
		select {
		case fn := <-posted:
			fn()
		case <-time.After(2 * time.Second):
			t.Fatal("art workers did not drain")
		}
	}
	var sidebarCount, foregroundCount int
	for len(requests) > 0 {
		if s := <-requests; strings.Contains(s, "sidebar-") {
			sidebarCount++
		} else if strings.Contains(s, "main-") {
			foregroundCount++
		}
	}
	t.Logf("650 playlists: %d sidebar requests and %d main artwork requests", sidebarCount, foregroundCount)
	if sidebarCount == 0 || sidebarCount > 25 || foregroundCount == 0 {
		t.Fatalf("requests: sidebar=%d focused=%d", sidebarCount, foregroundCount)
	}
	if a.art.art[regularCoverRequest(pl.CoverURL, 320)] == nil {
		found := false
		for k, v := range a.art.art {
			if strings.Contains(k, "main-header") && v.bmp != nil {
				found = true
			}
		}
		if !found {
			t.Fatal("actual playlist header never decoded")
		}
	}
}
