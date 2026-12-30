package app

import (
	"context"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/l10n"
	"vinyl/internal/player"
	"vinyl/internal/spotify"
)

func karaokeAppFixture(t *testing.T) (*app, *localFixtureTransport) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.OnboardingTourCompleted = true
	a.modelPacks.known, a.modelPacks.karaokeReady = true, true
	q := &a.localFiles
	q.initialize(.5)
	q.catalog.loaded = true
	q.active, q.gen, q.current, q.duration, q.position = true, 1, 0, 3, 1
	q.nextID = 1
	q.observed = time.Now()
	path := filepath.Join(t.TempDir(), "song.wav")
	if e := os.WriteFile(path, fixturePreviewWAV(3), 0600); e != nil {
		t.Fatal(e)
	}
	q.songs = []localSong{{id: 1, path: path, name: "Synthetic song", duration: 3}}
	q.revision++
	f := &localFixtureTransport{files: map[int]*os.File{}, clips: map[int][]byte{}}
	q.transport = f
	q.catalog.registered = map[int]bool{1: true}
	a.route = route{page: pageLocalFiles}
	return a, f
}

func TestLocalKaraokeControlEveryVisualizer(t *testing.T) {
	testLanguage(t, "en")
	prev := crossfadeHere
	crossfadeHere = true
	defer func() { crossfadeHere = prev }()
	a, _ := karaokeAppFixture(t)
	defer a.localFiles.close()
	count := func(v *ui.Tester) int {
		n := 0
		for _, e := range v.AccessAll() {
			if e.Role == ui.RoleButton && e.Name == "Karaoke" && !e.Offscreen {
				n++
			}
		}
		return n
	}
	v := ui.NewTester(a.view, 1320, 840)
	v.SetPreferences(ui.Preferences{ReduceMotion: true})
	v.Frame()
	if n := count(v); n != 1 {
		t.Fatalf("dock Karaoke controls %d", n)
	}
	a.nowPlaying = true
	for _, mode := range append(append([]string{}, visualizerModes[:]...), prismMode) {
		a.settings.LyricsVisualizer = mode
		a.npPane = paneLyrics
		v.Frame()
		v.Advance(300 * time.Millisecond)
		v.Frame()
		if n := count(v); n != 1 {
			t.Errorf("%s Karaoke controls %d", mode, n)
		}
	}
	for _, pane := range []int{paneStage, paneQueue} {
		a.settings.LyricsVisualizer = "album"
		a.npPane = pane
		v.Frame()
		v.Advance(300 * time.Millisecond)
		v.Frame()
		if n := count(v); n != 1 {
			t.Errorf("pane %d Karaoke controls %d", pane, n)
		}
	}
	a.nowPlaying = false
	a.localFiles.active = false
	a.pl.Cue([]spotify.Track{{ID: "provider-fixture", Name: "Provider fixture"}})
	v.Frame()
	if n := count(v); n != 1 {
		t.Fatalf("provider Karaoke controls %d", n)
	}
}
func fixtureFullKaraoke(seconds int) []byte {
	n := seconds * 44100
	b := make([]byte, 68+n*8)
	le := binary.LittleEndian
	copy(b, "RIFF")
	le.PutUint32(b[4:], uint32(len(b)-8))
	copy(b[8:], "WAVEfmt ")
	le.PutUint32(b[16:], 40)
	le.PutUint16(b[20:], 0xfffe)
	le.PutUint16(b[22:], 4)
	le.PutUint32(b[24:], 44100)
	le.PutUint32(b[28:], 352800)
	le.PutUint16(b[32:], 8)
	le.PutUint16(b[34:], 16)
	le.PutUint16(b[36:], 22)
	le.PutUint16(b[38:], 16)
	le.PutUint32(b[40:], 0x33)
	copy(b[44:], []byte{1, 0, 0, 0, 0, 0, 16, 0, 128, 0, 0, 170, 0, 56, 155, 113})
	copy(b[60:], "data")
	le.PutUint32(b[64:], uint32(n*8))
	return b
}
func TestLocalKaraokePrepareAndSliders(t *testing.T) {
	for _, lang := range []string{"en", "ar"} {
		t.Run(lang, func(t *testing.T) {
			testLanguage(t, lang)
			prev := crossfadeHere
			crossfadeHere = true
			defer func() { crossfadeHere = prev }()
			a, f := karaokeAppFixture(t)
			q := &a.localFiles
			defer q.close()
			updates := make(chan func(), 4)
			q.post = func(fn func()) { updates <- fn }
			q.run = func(ctx context.Context, args ...string) ([]byte, error) {
				if len(args) != 3 || args[0] != "karaoke-full" || args[1] != q.songs[0].path {
					return nil, fmt.Errorf("wrong song request")
				}
				if e := os.WriteFile(args[2], fixtureFullKaraoke(3), 0600); e != nil {
					return nil, e
				}
				return []byte(`{"ok":true,"action":"karaoke-full","pack":"karaoke","karaokeReady":true,"results":{"frames":132300,"stems":4}}`), nil
			}
			v := ui.NewTester(a.view, 1320, 840)
			v.SetPreferences(ui.Preferences{ReduceMotion: true})
			if lang == "ar" {
				v.SetDirection(ui.RightToLeft)
			}
			v.Frame()
			click(t, v, l10n.T("Karaoke"))
			click(t, v, l10n.T("Prepare Karaoke"))
			if !q.karaoke.running || f.count("karaoke") != 0 {
				t.Fatal("worker didn't start")
			}
			select {
			case fn := <-updates:
				fn()
			case <-time.After(5 * time.Second):
				t.Fatal("worker callback absent")
			}
			if f.count("karaoke") != 1 || q.karaoke.asset == 0 || q.karaoke.enabled {
				t.Fatalf("invalid ready stage %+v", q.karaoke)
			}
			a.localDeckEvent(player.LocalDeckEvent{Kind: "karaoke-ready", Gen: q.gen, ID: 1, Duration: 3, Position: 1, Playing: false})
			v.Frame()
			if !q.karaoke.enabled {
				t.Fatal("prepared playback did not activate")
			}
			for _, label := range []string{"Vocals", "Instruments"} {
				slider, ok := v.AccessByRole(ui.RoleSlider, l10n.T(label))
				if !ok {
					t.Fatalf("missing %s slider", label)
				}
				v.ClickAt(slider.Bounds.X+slider.Bounds.W*.35, slider.Bounds.Y+slider.Bounds.H/2)
				v.Frame()
			}
			if f.count("karaokeLevels") < 2 || q.karaoke.vocals == 100 || q.karaoke.instruments == 100 {
				t.Fatal("dual levels not sent")
			}
			saveTestFrame(t, v, "Vynero-karaoke-"+lang+".png")
			dir := q.karaoke.dir
			click(t, v, l10n.T("Turn off Karaoke"))
			if f.count("karaokeOff") != 1 || !q.karaoke.switching {
				t.Fatal("no original restore")
			}
			a.localDeckEvent(player.LocalDeckEvent{Kind: "karaoke-off", Gen: q.gen, ID: 1, Duration: 3, Position: 1})
			v.Frame()
			if q.karaoke.asset != 0 || q.karaoke.enabled {
				t.Fatal("prepared asset leaked")
			}
			if _, e := os.Stat(dir); !os.IsNotExist(e) {
				t.Fatal("temporary Karaoke data survived")
			}
		})
	}
}

// Spotify metadata-only playback must expose the same movable UI controls,
// without initiating a worker, changing local stems, or adjusting stream volume.
func TestKaraokeProviderControlsAreUIOnly(t *testing.T) {
	for _, lang := range []string{"en", "ar"} {
		t.Run(lang, func(t *testing.T) {
			testLanguage(t, lang)
			prior := crossfadeHere
			crossfadeHere = true
			defer func() { crossfadeHere = prior }()
			a, f := karaokeAppFixture(t)
			defer a.localFiles.close()
			q := &a.localFiles
			q.active = false
			q.karaoke.vocals, q.karaoke.instruments = 77, 65
			a.pl.Cue([]spotify.Track{{ID: "provider-fixture", Name: "Provider fixture"}})
			startVolume := a.volume
			workerCalls := 0
			q.run = func(context.Context, ...string) ([]byte, error) {
				workerCalls++
				return nil, fmt.Errorf("unexpected worker")
			}
			v := ui.NewTester(a.view, 1320, 840)
			v.SetPreferences(ui.Preferences{ReduceMotion: true})
			if lang == "ar" {
				v.SetDirection(ui.RightToLeft)
			}
			v.Frame()
			click(t, v, l10n.T("Karaoke"))
			for _, label := range []string{"Vocals", "Instruments"} {
				slider, ok := v.AccessByRole(ui.RoleSlider, l10n.T(label))
				if !ok || slider.Disabled {
					t.Fatalf("no movable %s slider", label)
				}
				v.ClickAt(slider.Bounds.X+slider.Bounds.W*.35, slider.Bounds.Y+slider.Bounds.H/2)
				v.Frame()
				after, ok := v.AccessByRole(ui.RoleSlider, l10n.T(label))
				if !ok || after.Now == slider.Now {
					t.Fatalf("%s slider did not move: %g", label, after.Now)
				}
			}
			if workerCalls != 0 || f.count("karaokeLevels") != 0 || f.count("karaoke") != 0 || q.karaoke.vocals != 77 || q.karaoke.instruments != 65 || a.volume != startVolume {
				t.Fatal("streaming UI triggered an audio operation")
			}
			if v.HasText(l10n.T("Prepare Karaoke")) {
				t.Fatal("streaming UI exposed local preparation")
			}
			saveTestFrame(t, v, "Karaoke-provider-"+lang+".png")
			click(t, v, l10n.T("Karaoke"))
			a.nowPlaying = true
			for _, mode := range append(append([]string{}, visualizerModes[:]...), prismMode) {
				a.settings.LyricsVisualizer = mode
				a.npPane = paneLyrics
				v.Frame()
				v.Advance(300 * time.Millisecond)
				v.Frame()
				if _, ok := v.AccessByRole(ui.RoleButton, l10n.T("Karaoke")); !ok {
					t.Errorf("missing Karaoke in %s", mode)
				}
			}
		})
	}
}
