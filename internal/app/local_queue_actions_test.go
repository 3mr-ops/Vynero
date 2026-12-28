package app

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/l10n"
)

func localQueuedIDs(q *localQueue) []int {
	out := make([]int, 0, q.limit())
	for _, s := range q.songs[:q.limit()] {
		out = append(out, s.id)
	}
	return out
}

func TestLocalSongQueueRightClick(t *testing.T) {
	for _, lang := range []string{"en", "ar"} {
		t.Run(lang, func(t *testing.T) {
			testLanguage(t, lang)
			a := newTestApp()
			a.settings = defaultSettings()
			q := &a.localFiles
			q.initialize(.5)
			q.catalog.loaded, q.catalog.scoped, q.catalog.playCount = true, true, 2
			q.catalog.original = []int{1, 2}
			q.songs = []localSong{{id: 1, name: "Current fixture", path: "one.wav"}, {id: 2, name: "Upcoming fixture", path: "two.wav"}, {id: 3, name: "New fixture", path: "three.wav"}, {id: 4, name: "Next fixture", path: "four.wav"}}
			q.current, q.gen, q.active, q.playing, q.mixEnabled = 0, 7, true, true, true
			q.position, q.duration, q.clipID, q.mixPrepared = 12, 60, 88, true
			f := &localFixtureTransport{files: map[int]*os.File{}, clips: map[int][]byte{88: {1}}}
			q.transport = f
			a.modelPacks.known, a.modelPacks.mixReady = true, false
			a.open(route{page: pageLocalFiles})
			v := ui.NewTester(a.view, 1500, 900)
			if lang == "ar" {
				v.SetDirection(ui.RightToLeft)
			}
			v.Frame()
			menu := func(name, action string) {
				t.Helper()
				if e := v.RightClick(name); e != nil {
					t.Fatal(e)
				}
				v.Frame()
				click(t, v, l10n.T(action))
				v.Frame()
			}
			menu("New fixture", "Add to queue")
			if !slices.Equal(localQueuedIDs(q), []int{1, 2, 3}) || q.clipID != 88 || !q.mixPrepared {
				t.Fatalf("append changed next model cue: %v, clip %d", localQueuedIDs(q), q.clipID)
			}
			menu("Next fixture", "Play next")
			if !slices.Equal(localQueuedIDs(q), []int{1, 4, 2, 3}) || q.clipID != 0 || q.current != 0 || q.position != 12 || f.count("load") != 0 {
				t.Fatalf("Play next restarted playback or failed to update next cue: %v", localQueuedIDs(q))
			}
			menu("New fixture", "Play next")
			if !slices.Equal(localQueuedIDs(q), []int{1, 3, 4, 2}) {
				t.Fatalf("already queued song did not move: %v", localQueuedIDs(q))
			}
			menu("New fixture", "Add to queue")
			if len(q.songs) != 4 || !slices.Equal(localQueuedIDs(q), []int{1, 3, 4, 2}) {
				t.Fatal("duplicate catalog or queue row")
			}
		})
	}
}

func TestLocalSongQueueDoesNotInterruptProvider(t *testing.T) {
	a, o, f, _ := handoffFixture(t)
	q := &a.localFiles
	a.addLocalQueueSong(localID(2), false)
	if o.pauses != 0 || f.count("load") != 0 || q.active || !slices.Equal(localQueuedIDs(q), []int{2}) {
		t.Fatal("queue action interrupted provider or queued wrong local song")
	}
	a.addLocalQueueSong(localID(1), true)
	if o.pauses != 0 || !slices.Equal(localQueuedIDs(q), []int{1, 2}) {
		t.Fatal("pending local queue not assembled")
	}
	a.playPendingLocalQueue()
	h := q.handoff
	if h == nil || o.pauses != 1 || f.count("load") != 0 {
		t.Fatal("explicit play should wait for provider pause")
	}
	o.sounding = false
	a.checkLocalHandoff(h, time.Now())
	if f.count("load") != 1 || !q.active || q.songs[q.current].id != 1 {
		t.Fatal("pending local queue did not play after confirmed handoff")
	}
}

func TestLocalSongQueueWhenIdleStartsOnlySelectedTrack(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	q := &a.localFiles
	q.initialize(.5)
	q.catalog.loaded = true
	for i, name := range []string{"One", "Two", "Three"} {
		path := filepath.Join(t.TempDir(), name+".wav")
		if e := os.WriteFile(path, fixturePreviewWAV(1), 0600); e != nil {
			t.Fatal(e)
		}
		q.songs = append(q.songs, localSong{id: i + 1, name: name, path: path})
	}
	f := &localFixtureTransport{files: map[int]*os.File{}, clips: map[int][]byte{}}
	q.transport = f
	defer q.close()
	// Warm all-songs view cache; explicit queue action must not reuse it.
	_ = a.localViewIndexes(nil)
	a.addLocalQueueSong(localID(2), false)
	if !slices.Equal(localQueuedIDs(q), []int{2}) || !q.active || f.count("load") != 1 {
		t.Fatalf("idle queue started entire library instead of selected track: %v", localQueuedIDs(q))
	}
}
