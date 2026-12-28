package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/spotify"
)

type handoffOutput struct {
	thumbTestOutput
	sounding bool
	pauses   int
}

func (o *handoffOutput) Pause()                  { o.pauses++ } // The renderer acknowledges separately.
func (o *handoffOutput) Playing() bool           { return o.sounding }
func (o *handoffOutput) Position() time.Duration { return 17 * time.Second }
func handoffFixture(t *testing.T) (*app, *handoffOutput, *localFixtureTransport, chan func()) {
	t.Helper()
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]spotify.Track{{ID: "provider-fixture-1", Name: "Retained fixture", Duration: 180000}, {ID: "provider-fixture-2", Name: "Retained next", Duration: 120000}})
	out := &handoffOutput{sounding: true}
	a.pl.AttachFixtureOutput(out)
	a.pl.Control = func(string, any) bool { t.Fatal("attempt to send remote playback command"); return true }
	q := &a.localFiles
	q.initialize(.5)
	q.catalog.loaded = true
	d := t.TempDir()
	for i, name := range []string{"Fixture Alpha", "Fixture Beta"} {
		path := filepath.Join(d, name+".wav")
		if e := os.WriteFile(path, fixturePreviewWAV(1), 0600); e != nil {
			t.Fatal(e)
		}
		q.songs = append(q.songs, localSong{id: i + 1, name: name, path: path})
	}
	f := &localFixtureTransport{files: map[int]*os.File{}, clips: map[int][]byte{}}
	q.transport = f
	post := make(chan func(), 4)
	q.post = func(fn func()) { post <- fn }
	t.Cleanup(q.close)
	return a, out, f, post
}
func TestLocalHandoffFromLibraryClick(t *testing.T) {
	testLanguage(t, "en")
	a, out, f, posted := handoffFixture(t)
	a.open(route{page: pageLocalFiles})
	v := ui.NewTester(a.view, 1200, 850)
	v.Frame()
	if out.pauses != 0 {
		t.Fatal("opening library paused streaming")
	}
	click(t, v, "Fixture Alpha")
	click(t, v, "Fixture Beta")
	if out.pauses != 1 || f.count("load") != 0 || a.localFiles.playing {
		t.Fatalf("premature/duplicate handoff: pause=%d loads=%d", out.pauses, f.count("load"))
	}
	out.sounding = false
	select {
	case fn := <-posted:
		fn()
	case <-time.After(time.Second):
		t.Fatal("no pause check")
	}
	q := &a.localFiles
	if !q.playing || f.count("load") != 1 || q.songs[q.current].id != 2 {
		t.Fatal("latest selection didn't start exactly once")
	}
	if a.pl.Playing() || a.pl.Current().ID != "provider-fixture-1" || len(a.pl.Queue()) != 2 || a.pl.Position() != 17*time.Second {
		t.Fatal("provider session or position changed")
	}
}
func TestLocalHandoffDoesNotGuessOrTakeRemote(t *testing.T) {
	t.Run("unacknowledged pause", func(t *testing.T) {
		a, o, f, _ := handoffFixture(t)
		a.playLocalView(nil, 0, false)
		h := a.localFiles.handoff
		if h == nil || o.pauses != 1 {
			t.Fatal("no pause pending")
		}
		a.checkLocalHandoff(h, h.deadline)
		o.sounding = false
		a.checkLocalHandoff(h, time.Now())
		if f.count("load") != 0 || a.localFiles.notice != localPauseFailed {
			t.Fatal("timeout started playback or hid failure")
		}
		a.playLocalView(nil, 0, false)
		if f.count("load") != 1 {
			t.Fatal("explicit retry after recovery didn't start")
		}
	})
	t.Run("remote output", func(t *testing.T) {
		a, o, f, _ := handoffFixture(t)
		a.connect = &connectState{cluster: spotify.ConnectCluster{Active: "different-device"}}
		a.playLocalView(nil, 0, false)
		if o.pauses != 0 || f.count("load") != 0 || a.localFiles.notice != localOnOtherDevice {
			t.Fatal("foreign device commandeered")
		}
	})
	t.Run("clear during switch", func(t *testing.T) {
		a, o, f, _ := handoffFixture(t)
		a.playLocalView(nil, 0, false)
		h := a.localFiles.handoff
		a.clearLocalQueue()
		o.sounding = false
		a.checkLocalHandoff(h, time.Now())
		if f.count("load") != 0 || a.localFiles.active {
			t.Fatal("stale request resurrected playback")
		}
	})
	t.Run("collection shuffle", func(t *testing.T) {
		a, o, f, _ := handoffFixture(t)
		q := &a.localFiles
		list := &localPlaylist{ID: "set", Name: "My offline set", Paths: []string{q.songs[1].path, q.songs[0].path}}
		a.playLocalView(list, -1, true)
		h := q.handoff
		o.sounding = false
		a.checkLocalHandoff(h, time.Now())
		if f.count("load") != 1 || q.catalog.playTitle != list.Name || q.catalog.playCount != 2 || !q.shuffle {
			t.Fatal("lost collection or shuffle")
		}
	})
}
