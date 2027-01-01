//go:build windows

package app

import (
	"context"
	"github.com/egoist/mygo/ui"
	"testing"
	"vinyl/internal/spotify"
)

func TestTaskbarFlyoutBrowserBack(t *testing.T) {
	for _, lang := range []string{"en", "ar"} {
		t.Run(lang, func(t *testing.T) {
			testLanguage(t, lang)
			a := newTestApp()
			a.settings = defaultSettings()
			s := &a.taskbarFlyout
			s.account = a.playlistFolderAccount()
			id := sampleAccessPlaylist
			a.setLibraryMine([]spotify.Playlist{{ID: id, Name: "Fixture playlist"}})
			s.selection, s.loading = id, id
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			s.progress.stop = cancel
			s.progress.partial = &spotify.Playlist{ID: id, Tracks: []spotify.Track{{ID: "fixture", Name: "Fixture track"}}}
			s.progress.pending = &taskbarPendingPlayback{at: 0, id: "fixture"}
			s.options = true
			s.adding = true
			v := ui.NewTester(a.taskbarFlyoutView, 348, 470)
			if lang == "ar" {
				v.SetDirection(ui.RightToLeft)
			}
			v.Frame()
			v.Key(0, ui.KeyBack)
			v.Frame()
			if s.options || !s.adding || s.selection != id || ctx.Err() != nil {
				t.Fatal("settings did not return to previous route")
			}
			v.Key(0, ui.KeyBack)
			v.Frame()
			if s.adding || s.selection != id || ctx.Err() != nil {
				t.Fatal("add did not return to track route")
			}
			gen := s.generation
			backKey := ui.KeyLeft
			if lang == "ar" {
				backKey = ui.KeyRight
			}
			v.Key(ui.Alt, backKey)
			v.Frame()
			if s.selection != "" || s.loading != "" || s.generation != gen+1 || ctx.Err() != context.Canceled || s.progress.pending != nil || s.progress.partial != nil {
				t.Fatal("back did not clear/cancel active partial playlist")
			}
			gen = s.generation
			v.Key(0, ui.KeyBack)
			v.Frame()
			if s.generation != gen {
				t.Fatal("root back changed route")
			}
		})
	}
}
