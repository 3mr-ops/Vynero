//go:build windows

package app

import (
	"bytes"
	"fmt"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"testing"
	"time"
	"vinyl/internal/l10n"
	"vinyl/internal/spotify"
)

func TestTaskbarFlyoutPosition(t *testing.T) {
	d := mygo.Display{WorkArea: mygo.Rectangle{X: 100, Y: 100, Width: 1000, Height: 800}}
	for _, bar := range []mygo.Rectangle{{X: 500, Y: 900, Width: 320, Height: 40}, {X: 500, Y: 60, Width: 320, Height: 40}, {X: 60, Y: 300, Width: 40, Height: 320}, {X: 1100, Y: 300, Width: 40, Height: 320}} {
		p := taskbarFlyoutPosition(d, bar, 348, 470)
		if p.X < 100 || p.X+348 > 1100 || p.Y < 100 || p.Y+470 > 900 {
			t.Fatalf("out of work area: %+v", p)
		}
	}
}
func TestTaskbarSnapPosition(t *testing.T) {
	occupied := []taskbarOccupiedSpan{{100, 340}, {720, 1000}}
	if got := taskbarSnapPosition(1200, 220, 220, occupied); got != 340 {
		t.Fatalf("snap %d", got)
	}
	if got := taskbarSnapPosition(1200, 220, 450, occupied); got != 450 {
		t.Fatalf("free position moved %d", got)
	}
	if got := taskbarSnapPosition(1200, 220, 970, occupied); got != 500 {
		t.Fatalf("nearest available %d", got)
	}
}
func TestTaskbarFlyoutPlaylistControls(t *testing.T) {
	for _, lang := range []string{"en", "ar"} {
		t.Run(lang, func(t *testing.T) {
			testLanguage(t, lang)
			a, _, _ := playingApp()
			a.taskbarFlyout.account = a.playlistFolderAccount()
			first := spotify.Track{ID: "first", Name: "First fixture song", Duration: 150000}
			second := spotify.Track{ID: "second", Name: "Second fixture song", Duration: 200000}
			p := &spotify.Playlist{ID: sampleAccessPlaylist, Name: "Fixture playlist", Owner: a.profile.UserID, TrackCount: 2, Tracks: []spotify.Track{first, second}}
			a.setLibraryMine([]spotify.Playlist{*p})
			a.setCachedPlaylist(p.ID, p)
			var selected int = -1
			var added string
			play, add := taskbarPlayProviderCollection, taskbarAddProviderSong
			t.Cleanup(func() { taskbarPlayProviderCollection = play; taskbarAddProviderSong = add })
			taskbarPlayProviderCollection = func(_ *app, got *spotify.Playlist, i int) {
				if got.ID == p.ID {
					selected = i
				}
			}
			taskbarAddProviderSong = func(_ *app, id string, _ spotify.Track) { added = id }
			var action string
			var sought time.Duration
			a.pl.Control = func(name string, v any) bool {
				action = name
				if name == "seek" {
					sought = v.(time.Duration)
				}
				return true
			}
			v := ui.NewTester(a.taskbarFlyoutView, 348, 470)
			if lang == "ar" {
				v.SetDirection(ui.RightToLeft)
			}
			v.Frame()
			if !v.HasText(p.Name) || !v.HasText(a.pl.Current().Name) {
				t.Fatalf("playlist or currently playing track missing: %v", v.Texts())
			}
			if err := v.Click(p.Name); err != nil {
				t.Fatal(err)
			}
			v.Frame()
			if a.taskbarFlyout.selection != p.ID || !v.HasText(second.Name) {
				t.Fatalf("collection open failed: %v", v.Texts())
			}
			if err := v.Click(second.Name); err != nil {
				t.Fatal(err)
			}
			v.Frame()
			if selected != 1 {
				t.Fatalf("selected track %d", selected)
			}
			if err := v.Click(l10n.T("Play/Pause")); err != nil {
				t.Fatal(err)
			}
			v.Frame()
			if action != "toggle" {
				t.Fatalf("shared playback: %q", action)
			}
			rail, ok := v.AccessByRole(ui.RoleSlider, l10n.T("Playback position"))
			if !ok {
				t.Fatal("missing seek slider")
			}
			v.ClickAt(rail.Bounds.X+rail.Bounds.W*.75, rail.Bounds.Y+rail.Bounds.H/2)
			v.Frame()
			if frac := float64(sought) / float64(a.pl.Duration()); frac < .60 || frac > .90 {
				t.Fatalf("seek selected %.2f", frac)
			}
			if err := v.Click(l10n.T("Add to playlist")); err != nil {
				t.Fatal(err)
			}
			v.Frame()
			if !a.taskbarFlyout.adding {
				t.Fatal("add mode missing")
			}
			if err := v.Click(p.Name); err != nil {
				t.Fatal(err)
			}
			v.Frame()
			if added != p.ID {
				t.Fatalf("wrong add destination: %q", added)
			}
			saveTestFrame(t, v, "taskbar-playlists-"+lang+".png")
		})
	}
}

func TestTaskbarFlyoutColdPlaylistAndStaleResult(t *testing.T) {
	a, _, _ := playingApp()
	s := &a.taskbarFlyout
	s.account = a.playlistFolderAccount()
	one := spotify.Playlist{ID: "spotify:playlist:00ExamplePlaylist00001", Name: "Cold playlist 1", Owner: a.profile.UserID}
	two := spotify.Playlist{ID: "spotify:playlist:00ExamplePlaylist00002", Name: "Cold playlist 2", Owner: a.profile.UserID}
	a.setLibraryMine([]spotify.Playlist{one, two})
	callbacks := map[string]func(*spotify.Playlist, error){}
	old := taskbarRequestPlaylist
	t.Cleanup(func() { taskbarRequestPlaylist = old })
	taskbarRequestPlaylist = func(_ *app, id string, got func(*spotify.Playlist, error)) { callbacks[id] = got }
	v := ui.NewTester(a.taskbarFlyoutView, 348, 470)
	v.Frame()
	if err := v.Click(one.Name); err != nil {
		t.Fatal(err)
	}
	v.Frame()
	if s.loading != one.ID || callbacks[one.ID] == nil {
		t.Fatal("cold playlist did not load")
	}
	if err := v.Click(l10n.T("Back")); err != nil {
		t.Fatal(err)
	}
	v.Frame()
	if err := v.Click(two.Name); err != nil {
		t.Fatal(err)
	}
	v.Frame()
	callbacks[one.ID](&one, nil)
	if a.playlists[one.ID] != nil || s.selection != two.ID {
		t.Fatal("stale result crossed into current page")
	}
	for i := range 600 {
		two.Tracks = append(two.Tracks, spotify.Track{ID: fmt.Sprintf("fixture-%d", i), Name: fmt.Sprintf("Track %d", i), Duration: 150000})
	}
	callbacks[two.ID](&two, nil)
	v.Frame()
	if !v.HasText("Track 0") || s.loading != "" {
		t.Fatal("large result not rendered")
	}
	// Navigation after the asynchronous result must not share old row storage.
	if err := v.Click(l10n.T("Back")); err != nil {
		t.Fatal(err)
	}
	v.Frame()
	if !v.HasText(one.Name) {
		t.Fatal("library could not be reopened")
	}
}
func TestTaskbarGearVisibleWithRoom(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	for _, tc := range []struct {
		w    int
		gear bool
	}{{220, false}, {250, false}, {270, true}, {282, true}, {368, true}} {
		v := ui.NewTester(a.taskbarView, tc.w, 40)
		v.Frame()
		if _, ok := v.Find("Volume"); !ok {
			t.Fatalf("volume missing %d", tc.w)
		}
		if _, ok := v.Find("Settings"); ok != tc.gear {
			t.Fatalf("wrong gear visibility %d", tc.w)
		}
	}
}

func TestTaskbarFlyoutPlaylistCount(t *testing.T) {
	a, _, _ := playingApp()
	unknown := spotify.Playlist{ID: "spotify:playlist:00ExamplePlaylist00001", Name: "Summary only"}
	known := spotify.Playlist{ID: "spotify:playlist:00ExamplePlaylist00002", Name: "Known count", TrackCount: 47}
	empty := spotify.Playlist{ID: "spotify:playlist:00ExamplePlaylist00003", Name: "Empty detail"}
	a.setLibraryMine([]spotify.Playlist{unknown, known, empty})
	a.setCachedPlaylist(empty.ID, &empty)
	entries := a.taskbarPlaylistEntries()
	if len(entries) != 3 || entries[0].countKnown || !entries[1].countKnown || entries[1].count != 47 || !entries[2].countKnown || entries[2].count != 0 {
		t.Fatalf("incorrect count states: %+v", entries)
	}
	a.taskbarFlyout.account = a.playlistFolderAccount()
	v := ui.NewTester(a.taskbarFlyoutView, 348, 470)
	v.Frame()
	if !v.HasText("\u2014") || !v.HasText("47") || !v.HasText("0") {
		t.Fatalf("incorrect count labels: %v", v.Texts())
	}
	unknown.TrackCount = 121
	unknown.Tracks = []spotify.Track{{ID: "fixture", Name: "Fixture"}}
	a.setCachedPlaylist(unknown.ID, &unknown)
	v.Frame()
	if got := a.taskbarPlaylistEntries()[0]; !got.countKnown || got.count != 121 {
		t.Fatalf("detail count not used: %+v", got)
	}
	if !v.HasText("121") || v.HasText("\u2014") {
		t.Fatalf("detail count not rendered: %v", v.Texts())
	}
}

func TestTaskbarFlyoutAppearanceAndMotion(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.TaskbarTheme = "ember"
	a.settings.TaskbarPalette = "rose"
	pl := spotify.Playlist{ID: sampleAccessPlaylist, Name: "Fixture playlist", Tracks: []spotify.Track{{ID: "test", Name: "Fixture track", Duration: 120000}}}
	a.setLibraryMine([]spotify.Playlist{pl})
	a.setCachedPlaylist(pl.ID, &pl)
	a.taskbarFlyout.account = a.playlistFolderAccount()
	v := ui.NewTester(a.taskbarFlyoutView, 348, 470)
	v.Frame()
	start := bytes.Clone(v.Image().Pix)
	v.Advance(20 * time.Millisecond)
	v.Advance(300 * time.Millisecond)
	v.Frame()
	settled := v.Image()
	if bytes.Equal(start, settled.Pix) {
		t.Fatal("popup did not animate on entry")
	}
	if settled.RGBAAt(175, 20) == settled.RGBAAt(260, 20) {
		t.Fatal("header is flat instead of using the taskbar skin")
	}
	saveTestFrame(t, v, "taskbar-flyout-ember.png")
	if err := v.Click(pl.Name); err != nil {
		t.Fatal(err)
	}
	v.Frame()
	start = bytes.Clone(v.Image().Pix)
	v.Advance(300 * time.Millisecond)
	v.Frame()
	if !v.HasText("Fixture track") || bytes.Equal(start, v.Image().Pix) {
		t.Fatal("playlist navigation failed to animate")
	}
	saveTestFrame(t, v, "taskbar-flyout-ember-detail.png")
	for _, theme := range taskbarThemes {
		a.settings.TaskbarTheme = theme.id
		a.taskbarFlyout.selection = ""
		v := ui.NewTester(a.taskbarFlyoutView, 348, 470)
		v.SetPreferences(ui.Preferences{ReduceMotion: true})
		v.Frame()
		if !v.HasText(pl.Name) {
			t.Fatalf("missing playlist after theme %s", theme.id)
		}
	}
}
