package player

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"vinyl/internal/lyrics"
	"vinyl/internal/spotify"
)

func TestLyricsTranslationDemandCancelsWithoutLosingText(t *testing.T) {
	started := make(chan struct{}, 2)
	canceled := make(chan struct{}, 2)
	respond := make(chan struct{}, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		started <- struct{}{}
		select {
		case <-r.Context().Done():
			canceled <- struct{}{}
		case <-respond:
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, "{\"translatedText\":[\"Visible translation.\"]}")
		}
	}))
	defer server.Close()
	posted := make(chan func(), 4)
	tr := spotify.Track{ID: "test-song"}
	p := &Player{post: func(f func()) { posted <- f }, track: &tr, lyricsLoaded: true,
		lyrics:        []lyrics.Line{{Text: "The original song."}},
		lyricsOptions: LyricsOptions{Language: "en", Endpoint: server.URL}}
	await := func(ch <-chan struct{}, msg string) {
		t.Helper()
		select {
		case <-ch:
		case <-time.After(time.Second):
			t.Fatal(msg)
		}
	}
	flush := func() {
		t.Helper()
		select {
		case fn := <-posted:
			fn()
		case <-time.After(time.Second):
			t.Fatal("translation completion not posted")
		}
	}
	p.SetLyricsTranslationDemand(false, false)
	p.translateCurrentLyrics()
	if p.lyricsTranslating {
		t.Fatal("translation ran without a displayed surface")
	}
	p.SetLyricsTranslationDemand(true, false)
	await(started, "displaying lyrics did not start a configured external request")
	p.SetLyricsTranslationDemand(false, false)
	await(canceled, "last surface closing did not cancel its request")
	flush()
	if p.lyrics[0].Text != "The original song." || p.HasLyricsTranslation() {
		t.Fatal("cancel lost original lyrics or applied a stale result")
	}
	p.SetLyricsTranslationDemand(true, false)
	await(started, "opening lyrics again did not restart translation")
	respond <- struct{}{}
	flush()
	if !p.HasLyricsTranslation() || len(p.lyricsCache) != 1 {
		t.Fatal("translation did not cache")
	}
	p.SetLyricsTranslationDemand(false, false)
	p.SetLyricsTranslationDemand(true, false)
	if p.lyricsTranslating || !p.HasLyricsTranslation() || len(p.lyricsCache) != 1 {
		t.Fatal("surface toggle discarded or refetched the cache")
	}
}

func TestBundledLyricsDemandWaitsForRuntimeReadiness(t *testing.T) {
	tr := spotify.Track{ID: "test-local"}
	p := &Player{track: &tr, lyricsLoaded: true, lyrics: []lyrics.Line{{Text: "Local fixture"}},
		lyricsOptions: LyricsOptions{Language: "en", Endpoint: BundledTranslationURL}}
	p.SetLyricsTranslationDemand(true, false)
	if p.lyricsTranslating || p.lyricsTranslationTried {
		t.Fatal("bundled request started before the job became ready")
	}
}

func TestManagedTranslationIdleReleaseKeepsCompletedAttemptAndCache(t *testing.T) {
	for _, result := range []struct {
		name, response string
		translated     bool
	}{
		{"translated", "Synthetic translated.", true}, {"empty", "", false},
	} {
		t.Run(result.name, func(t *testing.T) {
			previous := bundledTranslationClient
			t.Cleanup(func() { bundledTranslationClient = previous })
			requests := make(chan struct{}, 10)
			bundledTranslationClient = &http.Client{Transport: m2mRoundTrip(func(r *http.Request) (*http.Response, error) {
				requests <- struct{}{}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"translatedText":["` + result.response + `"]}`))}, nil
			})}
			posts := make(chan func(), 4)
			tr := spotify.Track{ID: "offline-synthetic"}
			p := &Player{track: &tr, post: func(f func()) { posts <- f }, lyricsLoaded: true,
				lyrics:        []lyrics.Line{{Text: "Synthetic original."}},
				lyricsOptions: LyricsOptions{Language: "en", Endpoint: BundledTranslationURL}}
			flush := func() {
				t.Helper()
				select {
				case <-requests:
				case <-time.After(time.Second):
					t.Fatal("no worker request")
				}
				select {
				case fn := <-posts:
					fn()
				case <-time.After(time.Second):
					t.Fatal("no completion")
				}
			}
			p.SetLyricsTranslationDemand(true, false)
			if !p.NeedsManagedLyricsTranslation() {
				t.Fatal("untranslated lyrics need worker")
			}
			p.SetLyricsTranslationDemand(true, true)
			if !p.NeedsManagedLyricsTranslation() {
				t.Fatal("active request lost worker demand")
			}
			flush()
			if p.NeedsManagedLyricsTranslation() || p.HasLyricsTranslation() != result.translated {
				t.Fatal("completed translation still demands worker or result lost")
			}
			// App releases worker while leaving the lyrics surface visible.
			p.SetLyricsTranslationDemand(true, false)
			if !p.lyricsTranslationTried || p.NeedsManagedLyricsTranslation() || p.lyrics[0].Text != "Synthetic original." {
				t.Fatal("worker shutdown reset the completed attempt or original lyrics")
			}
			p.SetLyricsTranslationDemand(true, true)
			if p.lyricsTranslating {
				t.Fatal("readiness change alone started duplicate translation")
			}
			p.SetLyricsTranslationDemand(true, false)
			if result.translated {
				if len(p.lyricsCache) != 1 {
					t.Fatal("completed result not cached")
				}
				p.fetchLyrics(p.gen, p.lyricsGen, tr) // synchronous cache hit, never fetches remotely
				if !p.HasLyricsTranslation() || p.NeedsManagedLyricsTranslation() {
					t.Fatal("cached lyrics requested a worker")
				}
			}
			p.cancelLyricsTranslation()
			next := spotify.Track{ID: "next-synthetic"}
			p.track = &next
			p.lyrics = nil
			p.lyricsLoaded = false
			if p.NeedsManagedLyricsTranslation() {
				t.Fatal("unknown lyrics requested worker")
			}
			p.lyrics = []lyrics.Line{{Text: "Next synthetic original."}}
			p.lyricsLoaded = true
			if !p.NeedsManagedLyricsTranslation() {
				t.Fatal("uncached next lyrics failed to request worker")
			}
			p.SetLyricsTranslationDemand(true, true)
			flush()
			if p.NeedsManagedLyricsTranslation() {
				t.Fatal("next completed attempt still demands worker")
			}
		})
	}
}
