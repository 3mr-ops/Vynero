//go:build windows

package app

import (
	"github.com/egoist/mygo/ui"
	"testing"
	"time"
	"vinyl/internal/spotify"
)

func TestTaskbarFlyoutAwayDelay(t *testing.T) {
	var d taskbarFlyoutAway
	now := time.Now()
	if hide, close := d.update(now, false); hide || close {
		t.Fatal("closed immediately")
	}
	if hide, close := d.update(now.Add(time.Second), true); hide || close {
		t.Fatal("hover did not cancel")
	}
	now = now.Add(2 * time.Second)
	d.update(now, false)
	if hide, close := d.update(now.Add(taskbarFlyoutAwayDelay-time.Millisecond), false); hide || close {
		t.Fatal("early close")
	}
	if hide, close := d.update(now.Add(taskbarFlyoutAwayDelay), false); !hide || close {
		t.Fatal("missing exit fade")
	}
	if hide, close := d.update(now.Add(taskbarFlyoutAwayDelay+time.Millisecond), true); hide || close {
		t.Fatal("reentry did not reverse exit")
	}
	now = now.Add(4 * time.Second)
	d.update(now, false)
	if hide, close := d.update(now.Add(taskbarFlyoutAwayDelay+taskbarFlyoutDismissFade), false); !hide || !close {
		t.Fatal("never dismissed")
	}
	r := taskbarRect{left: -300, top: 15, right: 10, bottom: 400}
	if !taskbarFlyoutContains(r, -4, 408) || taskbarFlyoutContains(r, 40, 408) {
		t.Fatal("physical cursor boundary incorrect")
	}
}

func TestTaskbarFlyoutGridAndThemeChoices(t *testing.T) {
	for _, lang := range []string{"en", "ar"} {
		t.Run(lang, func(t *testing.T) {
			testLanguage(t, lang)
			for i, spec := range taskbarThemes {
				labels, selected := taskbarFlyoutThemeChoices(spec.id)
				seen := map[string]bool{}
				for _, label := range labels {
					if seen[label] {
						t.Fatalf("duplicate theme %q", label)
					}
					seen[label] = true
				}
				if selected != labels[i] {
					t.Fatal("theme selection mismatch")
				}
			}
			a, _, _ := playingApp()
			a.settings.TaskbarFlyoutGrid = true
			a.settings.TaskbarTheme = "theme-nothing"
			a.settings.TaskbarPalette = "rose"
			p := spotify.Playlist{ID: sampleAccessPlaylist, Name: "Fixture playlist", TrackCount: 1, Tracks: []spotify.Track{{ID: "track", Name: "Fixture track", Duration: 120000}}}
			a.setLibraryMine([]spotify.Playlist{p, {ID: "spotify:playlist:00ExamplePlaylist00002", Name: "Second playlist"}, {ID: "spotify:playlist:00ExamplePlaylist00003", Name: "Third playlist"}, {ID: "spotify:playlist:00ExamplePlaylist00004", Name: "Fourth playlist"}})
			a.setCachedPlaylist(p.ID, &p)
			a.taskbarFlyout.account = a.playlistFolderAccount()
			v := ui.NewTester(a.taskbarFlyoutView, 348, 470)
			if lang == "ar" {
				v.SetDirection(ui.RightToLeft)
			}
			v.Frame()
			v.Advance(300 * time.Millisecond)
			v.Frame()
			if !v.HasText("Fixture playlist") || !v.HasText("Second playlist") || !v.HasText("Third playlist") || !v.HasText("Fourth playlist") {
				t.Fatal("grid missing cards")
			}
			one, _ := v.Find("Fixture playlist")
			two, _ := v.Find("Second playlist")
			three, _ := v.Find("Third playlist")
			four, _ := v.Find("Fourth playlist")
			if one.Y != two.Y || two.Y != three.Y || four.Y <= one.Y || one.W > 101 || two.W > 101 || three.W > 101 {
				t.Fatalf("three compact columns not aligned: %v %v %v %v", one, two, three, four)
			}
			saveTestFrame(t, v, "taskbar-popup-grid-"+lang+".png")
			if err := v.Click(p.Name); err != nil {
				t.Fatal(err)
			}
			v.Advance(300 * time.Millisecond)
			v.Frame()
			if !v.HasText("Fixture track") {
				t.Fatal("grid navigation missing tracks")
			}
			saveTestFrame(t, v, "taskbar-popup-tracks-"+lang+".png")
		})
	}
}

func TestTaskbarGridMetrics(t *testing.T) {
	for _, w := range []float32{200, 260, 300, 348, 420} {
		cols, size := taskbarGridMetrics(w)
		if size > 92 || size < 58 || float32(cols)*(size+8)+float32(cols-1)*6+24 > w {
			t.Fatalf("grid overflows for width %.0f: %d / %g", w, cols, size)
		}
		if w >= 300 && cols != 3 || w < 300 && cols != 2 {
			t.Fatal("wrong adaptive columns")
		}
	}
}

func TestTaskbarLikedSongsCoverUsesLibraryArtwork(t *testing.T) {
	a := newTestApp()
	for _, size := range []float32{31, 92} {
		v := ui.NewTester(func(c *ui.Context) {
			a.taskbarPlaylistArt(c, taskbarPlaylistEntry{id: spotify.LikedURI}, 160, size, 4, taskbarWidgetColors("", "theme-default", "", ui.Hex("#fff")))
		}, int(size), int(size))
		v.Frame()
		img := v.Image()
		top := img.RGBAAt(5, 5)
		bottom := img.RGBAAt(int(size)-6, int(size)-6)
		if int(top.B) < int(top.R)+35 || int(bottom.G) < int(top.G)+20 {
			t.Fatalf("Liked Songs lost proper artwork: %v %v", top, bottom)
		}
	}
}
