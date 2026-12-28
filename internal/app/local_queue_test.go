package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/localmeta"
	"vinyl/internal/player"
)

type localCommand struct {
	action string
	args   []any
}
type localFixtureTransport struct {
	files map[int]*os.File
	clips map[int][]byte
	sent  []localCommand
}

func (t *localFixtureTransport) RegisterFile(id int, f *os.File) error { t.files[id] = f; return nil }
func (t *localFixtureTransport) RegisterClip(id int, b []byte) error   { t.clips[id] = b; return nil }
func (t *localFixtureTransport) Remove(id int) {
	if f := t.files[id]; f != nil {
		f.Close()
		delete(t.files, id)
	}
	delete(t.clips, id)
}
func (t *localFixtureTransport) Send(action string, args ...any) {
	t.sent = append(t.sent, localCommand{action, args})
}
func (t *localFixtureTransport) Close() {
	for id := range t.files {
		t.Remove(id)
	}
	t.clips = map[int][]byte{}
}
func (t *localFixtureTransport) count(action string) int {
	n := 0
	for _, c := range t.sent {
		if c.action == action {
			n++
		}
	}
	return n
}

// Actual Library navigation and queue actions remain separate from provider
// playback. A confident model prepares one segment and adopts its incoming
// cue without loading the already-playing track again.
func TestLocalFilesQueueUI(t *testing.T) {
	testLanguage(t, "en")
	was := crossfadeHere
	crossfadeHere = true
	defer func() { crossfadeHere = was }()
	a := newTestApp()
	a.settings = defaultSettings()
	a.modelPacks.known, a.modelPacks.mixReady = true, true
	q := &a.localFiles
	defer q.close()
	d := t.TempDir()
	paths := []string{filepath.Join(d, "generated-1.wav"), filepath.Join(d, "generated-2.wav")}
	for _, p := range paths {
		if err := os.WriteFile(p, fixturePreviewWAV(3), 0600); err != nil {
			t.Fatal(err)
		}
	}
	q.choose = func(_ *app, got func([]string, error)) { got(paths, nil) }
	f := &localFixtureTransport{files: map[int]*os.File{}, clips: map[int][]byte{}}
	q.newTransport = func(cb func(player.LocalDeckEvent)) (localTransport, error) { return f, nil }
	updates := make(chan func(), 4)
	q.post = func(fn func()) { updates <- fn }
	q.run = func(ctx context.Context, args ...string) ([]byte, error) {
		if len(args) != 4 || args[0] != "mix-segment" || args[1] != paths[0] || args[2] != paths[1] {
			return nil, fmt.Errorf("wrong selected paths: %v", args)
		}
		if err := os.WriteFile(args[3], fixturePreviewWAV(1), 0600); err != nil {
			return nil, err
		}
		return []byte(`{"ok":true,"action":"mix-segment","pack":"automix","automixReady":true,"results":{"planVersion":2,"modeId":"beat-blend","beatMatched":true,"confidence":0.8,"clipStartOutgoingSeconds":2,"clipResumeIncomingSeconds":1,"transitionSeconds":1,"secondsRendered":1,"endSpeed":1,"previewLeadSeconds":0,"previewTailSeconds":0}}`), nil
	}
	v := ui.NewTester(a.view, 1500, 1000)
	v.Frame()
	click(t, v, "Local files")
	if a.route.page != pageLocalFiles {
		t.Fatal("not navigated to local files")
	}
	click(t, v, "Add music")
	click(t, v, "Add local songs")
	if len(q.songs) != 2 {
		t.Fatal("local songs not registered")
	}
	click(t, v, "Library options")
	click(t, v, "Playback options")
	sw, ok := v.AccessByRole(ui.RoleSwitch, "Adaptive Transition")
	if !ok {
		t.Fatal("no local model toggle")
	}
	if !q.mixEnabled {
		t.Fatal("local model must be enabled by default")
	}
	v.ClickAt(sw.Bounds.X+sw.Bounds.W/2, sw.Bounds.Y+sw.Bounds.H/2)
	v.Frame()
	if q.mixEnabled {
		t.Fatal("local model toggle did not disable")
	}
	sw, ok = v.AccessByRole(ui.RoleSwitch, "Adaptive Transition")
	if !ok {
		t.Fatal("no local model toggle after disable")
	}
	v.ClickAt(sw.Bounds.X+sw.Bounds.W/2, sw.Bounds.Y+sw.Bounds.H/2)
	v.Frame()
	if !q.mixEnabled {
		t.Fatal("local model toggle did not re-enable")
	}
	click(t, v, "Done")
	click(t, v, "generated-1")
	if !q.playing || a.pl.Playing() || len(a.pl.Queue()) != 0 || f.count("load") != 1 {
		t.Fatal("local playback changed provider or failed")
	}
	select {
	case done := <-updates:
		done()
		v.Frame()
	case <-time.After(5 * time.Second):
		t.Fatalf("model plan missing: enabled=%v playing=%v planning=%v status=%q", q.mixEnabled, q.playing, q.planning, q.mixStatus)
	}
	if f.count("prepare") != 1 || len(f.clips) != 1 {
		t.Fatalf("plan not installed; %s", q.mixStatus)
	}
	old, next := q.songs[0].id, q.songs[1].id
	a.localDeckEvent(player.LocalDeckEvent{Kind: "mixing", Gen: q.gen, ID: old, Next: next, Position: 2, Duration: 3, Playing: true})
	a.localDeckEvent(player.LocalDeckEvent{Kind: "advanced", Gen: q.gen, ID: next, Position: 1, Duration: 3, Playing: true})
	v.Frame()
	if q.current != 1 || q.position != 1 || q.mixing || f.count("load") != 1 || len(f.clips) != 0 {
		t.Fatal("incoming song was reloaded instead of adopting cue")
	}
	v.Advance(time.Second)
	v.Frame()
	saveTestFrame(t, v, "Vynero-local-queue.png")
	click(t, v, "Play/Pause")
	if q.playing || f.count("pause") < 1 {
		t.Fatal("local pause failed")
	}
	click(t, v, "Library options")
	click(t, v, "Clear local queue")
	click(t, v, "Cancel")
	if !q.active || q.current != 1 {
		t.Fatal("cancelling clear stopped the queue")
	}
	click(t, v, "Library options")
	click(t, v, "Clear local queue")
	click(t, v, "Clear queue")
	if len(q.songs) != 2 || q.current != -1 || q.active || q.playing || len(f.files) != 0 {
		t.Fatal("queue clear leaked registered files")
	}
}

// A known consecutive album pair keeps its original transition even while
// adaptive analysis is enabled; distinct album tracks remain eligible.
func TestLocalAdaptiveKeepsAlbumContinuity(t *testing.T) {
	a := newTestApp()
	q := &a.localFiles
	q.initialize(.5)
	q.current, q.playing, q.mixEnabled = 0, true, true
	q.transport = &localFixtureTransport{files: map[int]*os.File{}, clips: map[int][]byte{}}
	q.songs = []localSong{{id: 1, name: "First", meta: localmeta.Track{Details: localmeta.Details{Album: "Original Album", AlbumArtist: "Album Artist", Artist: "Singer One"}}}, {id: 2, name: "Second", meta: localmeta.Track{Details: localmeta.Details{Album: "Original Album", AlbumArtist: "Album Artist", Artist: "Singer Two"}}}}
	a.modelPacks.known, a.modelPacks.mixReady = true, true
	a.planLocalMix()
	if q.planning || q.mixStatus != "Keeping the original transition for this track." || !a.localKeepsAlbumTransition() {
		t.Fatal("adaptive analysis attempted to replace an album transition")
	}
	q.songs[1].meta.Album = "Another Album"
	if a.localKeepsAlbumTransition() {
		t.Fatal("separate album pair ineligible")
	}
}
