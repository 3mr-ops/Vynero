//go:build windows

package app

import (
	"errors"
	"github.com/egoist/mygo/ui"
	"image"
	"image/color"
	"testing"
	"time"
	"vinyl/internal/spotify"
)

func TestTaskbarFlyoutProgressivePlaylist(t *testing.T) {
	for _, lang := range []string{"en", "ar"} {
		t.Run(lang, func(t *testing.T) {
			testLanguage(t, lang)
			a, _, _ := playingApp()
			a.taskbarFlyout.account = a.playlistFolderAccount()
			id := sampleAccessPlaylist
			summary := spotify.Playlist{ID: id, Name: "Fixture playlist"}
			a.setLibraryMine([]spotify.Playlist{summary})
			cover := "https://example.invalid/synthetic-flyout-art"
			img := image.NewRGBA(image.Rect(0, 0, 48, 48))
			for y := 0; y < 48; y++ {
				for x := 0; x < 48; x++ {
					img.Set(x, y, color.RGBA{R: 250, G: 31, B: 150, A: 255})
				}
			}
			a.art.art[regularCoverRequest(cover, 48)] = &artwork{bmp: ui.NewBitmap(img)}
			one := spotify.Track{ID: "fixture-1", Name: "First fixture track", UID: "u1", Duration: 121000, Album: spotify.Album{PicURL: cover}}
			two := spotify.Track{ID: "fixture-2", Name: "Second fixture track", UID: "u2", Duration: 100000}
			old, play := taskbarRequestPlaylistProgress, taskbarPlayProviderCollection
			t.Cleanup(func() { taskbarRequestPlaylistProgress = old; taskbarPlayProviderCollection = play })
			var publish func(*spotify.Playlist)
			var done func(*spotify.Playlist, error)
			calls := 0
			taskbarRequestPlaylistProgress = func(_ *app, _ string, p func(*spotify.Playlist), d func(*spotify.Playlist, error)) {
				calls++
				publish = p
				done = d
			}
			selected, count := -1, 0
			taskbarPlayProviderCollection = func(_ *app, p *spotify.Playlist, i int) { selected = i; count = len(p.Tracks) }
			a.pl.Control = func(string, any) bool { return true }
			v := ui.NewTester(a.taskbarFlyoutView, 348, 470)
			if lang == "ar" {
				v.SetDirection(ui.RightToLeft)
			}
			v.Frame()
			if err := v.Click(summary.Name); err != nil {
				t.Fatal(err)
			}
			v.Frame()
			a.taskbarOpenPlaylist(id) // no duplicate during loading
			if calls != 1 || publish == nil {
				t.Fatalf("duplicate/no request: %d", calls)
			}
			p := &spotify.Playlist{ID: id, Name: summary.Name, TrackCount: 2, Tracks: []spotify.Track{one}}
			publish(p)
			v.Frame()
			v.Advance(400 * time.Millisecond)
			v.Frame()
			if !v.HasText(one.Name) || a.playlists[id] != nil || a.taskbarFlyout.loading != id {
				t.Fatal("partial rows missing or global cache contaminated")
			}
			pixels := v.Image()
			pink := 0
			for y := 0; y < pixels.Bounds().Dy(); y++ {
				for x := 0; x < pixels.Bounds().Dx(); x++ {
					c := pixels.RGBAAt(x, y)
					if c.R > 230 && c.G < 60 && c.B > 110 && c.B < 190 {
						pink++
					}
				}
			}
			if pink < 100 {
				t.Fatalf("track cover not visible: %d pixels", pink)
			}
			if err := v.Click(one.Name); err != nil {
				t.Fatal(err)
			}
			v.Frame()
			if selected != -1 || a.taskbarFlyout.progress.pending == nil {
				t.Fatal("partial playback started rather than queued")
			}
			full := &spotify.Playlist{ID: id, Name: summary.Name, TrackCount: 2, Tracks: []spotify.Track{one, two}}
			done(full, nil)
			v.Frame()
			if selected != 0 || count != 2 || a.playlists[id] != full || a.taskbarFlyout.loading != "" {
				t.Fatalf("full collection playback failed: %d/%d", selected, count)
			}
		})
	}
}

func TestTaskbarFlyoutProgressiveFailureAndStale(t *testing.T) {
	a, _, _ := playingApp()
	a.taskbarFlyout.account = a.playlistFolderAccount()
	id, other := sampleAccessPlaylist, "spotify:playlist:00ExamplePlaylist00009"
	old := taskbarRequestPlaylistProgress
	t.Cleanup(func() { taskbarRequestPlaylistProgress = old })
	var partial func(*spotify.Playlist)
	var done func(*spotify.Playlist, error)
	taskbarRequestPlaylistProgress = func(_ *app, _ string, p func(*spotify.Playlist), d func(*spotify.Playlist, error)) {
		partial = p
		done = d
	}
	a.taskbarOpenPlaylist(id)
	p := &spotify.Playlist{ID: id, TrackCount: 3, Tracks: []spotify.Track{{ID: "fixture", Name: "Visible fixture"}}}
	partial(p)
	a.taskbarPlaySelected(id, 0, false)
	done(nil, errors.New("fixture failure"))
	if a.playlists[id] != nil || a.taskbarFlyout.failed != id || a.taskbarFlyout.progress.partial != p || a.taskbarFlyout.progress.pending != nil {
		t.Fatal("failure contaminated cache or pending play")
	}
	a.taskbarOpenPlaylist(id)
	stalePage, staleDone := partial, done
	a.taskbarOpenPlaylist(other)
	stalePage(p)
	staleDone(p, nil)
	if a.playlists[id] != nil || a.taskbarFlyout.progress.partial != nil || a.taskbarFlyout.loading != other {
		t.Fatal("stale progressive request escaped its selection")
	}
}
