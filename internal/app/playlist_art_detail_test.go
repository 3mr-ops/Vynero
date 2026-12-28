package app

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"vinyl/internal/spotify"
)

// The same fake mosaic is tiny in the sidebar and sharp in the large view.
// Recover from a transient failure without throwing away the visible thumbnail,
// waiting for restart, requesting unrelated art, or duplicating workers.
func TestPlaylistCoverUpgradesEmergencyThumbnail(t *testing.T) {
	posted := make(chan func(), 16)
	c := newArtCache(func(fn func()) { posted <- fn })
	now := time.Now()
	c.now = func() time.Time { return now }
	defer func() {
		if c.retryWake != nil {
			c.retryWake.Stop()
		}
	}()
	c.dir = t.TempDir()
	const host = "https://mosaic.scdn.co/"
	ids := strings.Repeat("12", 20)
	supplied := host + "60/" + ids
	if err := os.WriteFile(coverFile(c.dir, supplied), recoveryPNG(t, 60), 0600); err != nil {
		t.Fatal(err)
	}
	full := recoveryPNG(t, 640)
	online, attempts := false, 0
	oldClient := spotify.Client
	spotify.Client = &http.Client{Transport: artRoundTrip(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != host+"640/"+ids {
			return nil, fmt.Errorf("unexpected URL: %s", r.URL)
		}
		attempts++
		if !online {
			return nil, errors.New("mock offline")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(full)), Header: make(http.Header)}, nil
	})}
	defer func() { spotify.Client = oldClient }()
	get := func() *artwork { return c.getCover(supplied, 600, false) }
	wait := func() {
		t.Helper()
		select {
		case f := <-posted:
			f()
		case <-time.After(5 * time.Second):
			t.Fatal("cover worker didn't finish")
		}
	}
	size := func(a *artwork) int {
		t.Helper()
		if a == nil || a.bmp == nil || a.failed {
			t.Fatal("lost visible cover")
		}
		w, _ := a.bmp.Size()
		return w
	}
	get()
	wait()
	if sz := size(get()); sz != 60 || attempts != 1 {
		t.Fatalf("first fallback=%d requests=%d", sz, attempts)
	}
	for range 100 {
		get()
	}
	if len(c.busy) != 0 || attempts != 1 {
		t.Fatal("upgrade started before retry window")
	}
	now = now.Add(16 * time.Second)
	online = true
	if sz := size(get()); sz != 60 {
		t.Fatalf("waiting for upgrade drew %d", sz)
	}
	for range 100 {
		if sz := size(get()); sz != 60 {
			t.Fatal("lost existing art")
		}
	}
	wait()
	if sz := size(get()); sz != 600 || attempts != 2 || !get().retryAt.IsZero() {
		t.Fatalf("final=%d, requests=%d", sz, attempts)
	}
	// Reuse the provider's 60px file in the small sidebar, not the 600px
	// header bitmap. A local disk hit makes no additional network request.
	c.getCover(supplied, 48, false)
	wait()
	if sz := size(c.getCover(supplied, 48, false)); sz != 48 || attempts != 2 {
		t.Fatalf("sidebar=%d, requests=%d", sz, attempts)
	}
}

// A genuinely unavailable larger rendition must not trigger endless network requests.
func TestPlaylistCoverUpgradeAttemptsAreBounded(t *testing.T) {
	c := newArtCache(func(func()) {})
	defer func() {
		if c.retryWake != nil {
			c.retryWake.Stop()
		}
	}()
	a := &artwork{}
	c.scheduleArtUpgrade(a)
	c.scheduleArtUpgrade(a)
	c.scheduleArtUpgrade(a)
	if !a.retryAt.IsZero() {
		t.Fatal("permanently missing primary would poll forever")
	}
}
