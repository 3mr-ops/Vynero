package app

import (
	"os"
	"testing"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/l10n"
	"vinyl/internal/player"
	"vinyl/internal/spotify"
)

func streamQueueFixture(t *testing.T) (*app, *localFixtureTransport) {
	t.Helper()
	a := newTestApp()
	a.settings = defaultSettings()
	q := &a.localFiles
	q.initialize(.5)
	q.catalog.loaded, q.catalog.scoped, q.catalog.playCount = true, true, 1
	q.songs = []localSong{{id: 1, name: "Generated local fixture", path: "fixture.wav"}}
	q.current, q.gen, q.active, q.playing, q.mixEnabled = 0, 7, true, true, true
	q.position, q.duration = 12, 20
	f := &localFixtureTransport{files: map[int]*os.File{}, clips: map[int][]byte{}}
	q.transport = f
	a.modelPacks.known, a.modelPacks.mixReady = true, true
	t.Cleanup(q.close)
	return a, f
}

func TestNativeSongMenuAddsToLocalQueue(t *testing.T) {
	was := crossfadeHere
	crossfadeHere = true
	defer func() { crossfadeHere = was }()
	for _, lang := range []string{"en", "ar"} {
		t.Run(lang, func(t *testing.T) {
			testLanguage(t, lang)
			a, f := streamQueueFixture(t)
			q := &a.localFiles
			nativeTrack := spotify.Track{ID: "stream-fixture-1", Name: "Streaming fixture", Duration: 180000}
			a.pl.Control = func(string, any) bool { t.Fatal("enqueue invoked provider"); return true }
			b := menuBuilder{
				item:      func(name string, _ *ui.SVG) bool { return name == l10n.T("Add to queue") },
				separator: func() {},
				submenu:   func(string, *ui.SVG, func(menuBuilder)) {},
			}
			a.buildSongItems(b, &nativeTrack, "")
			if len(q.streamingTail) != 1 || len(a.playbackPlayer().Queue()) != 2 || a.playbackPlayer().Queue()[1].ID != nativeTrack.ID || a.playbackPlayer().Queue()[1].Local || !q.active || !q.playing || f.count("stop") != 0 || q.position != 12 {
				t.Fatal("provider item not added to active local queue without playback changes")
			}
			a.buildSongItems(b, &nativeTrack, "")
			if len(q.streamingTail) != 1 {
				t.Fatal("duplicated streaming tail")
			}
			st, ok := a.localAdaptiveStatus()
			if !ok || st.short != "Streaming next" || st.working {
				t.Fatalf("incorrect local model state %+v", st)
			}
		})
	}
}

func TestLocalQueueHandsOffStreamingTailAtEnd(t *testing.T) {
	a, f := streamQueueFixture(t)
	q := &a.localFiles
	first, second := spotify.Track{ID: "native-a", Name: "Streaming one", Duration: 180000}, spotify.Track{ID: "native-b", Name: "Streaming two", Duration: 150000}
	a.addStreamingToLocalQueue(first)
	a.addStreamingToLocalQueue(second)
	var got player.QueueRequest
	calls := 0
	a.pl.Control = func(action string, value any) bool {
		if action != "play" {
			t.Fatalf("unexpected provider control %s", action)
		}
		got = value.(player.QueueRequest)
		calls++
		return true
	}
	a.localDeckEvent(player.LocalDeckEvent{Kind: "ended", Gen: 7, ID: 1, Position: 20, Duration: 20})
	if calls != 1 || len(got.Tracks) != 2 || got.Tracks[0].ID != first.ID || got.Tracks[1].ID != second.ID || got.Start != 0 || got.Tracks[0].Local || q.active || q.playing || f.count("stop") != 1 {
		t.Fatalf("handoff incorrect: calls %d, queue %+v", calls, got)
	}
	if len(q.streamingTail) != 2 || q.streamingHandoffID != first.ID {
		t.Fatal("tail discarded before provider confirmation")
	}
	a.localDeckEvent(player.LocalDeckEvent{Kind: "ended", Gen: 7, ID: 1, Position: 20, Duration: 20})
	if calls != 1 {
		t.Fatal("late local event restarted provider")
	}
	// Only the confirmed provider song clears the pending handoff.
	a.pl.Cue([]spotify.Track{first, second})
	a.pl.AttachFixtureOutput(&handoffOutput{sounding: true})
	a.acknowledgeLocalStreamingTail()
	if len(q.streamingTail) != 0 || q.streamingHandoffID != "" {
		t.Fatal("confirmed provider handoff did not clear tail")
	}
}

func TestLocalStreamingTailDoesNotTakeRemoteDevice(t *testing.T) {
	a, f := streamQueueFixture(t)
	q := &a.localFiles
	a.connect = &connectState{cluster: spotify.ConnectCluster{Active: "different-device"}}
	a.pl.Control = func(string, any) bool { t.Fatal("remote session command"); return true }
	a.addStreamingToLocalQueue(spotify.Track{ID: "native-a", Name: "Streaming fixture"})
	if a.playLocalStreamingTail(0) || len(q.streamingTail) != 1 || f.count("stop") != 0 {
		t.Fatal("streaming tail commandeered remote device")
	}
}
