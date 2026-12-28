package app

import (
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func fixturePreviewWAV(sec int) []byte {
	n := sec * 44100
	b := make([]byte, 44+4*n)
	copy(b, "RIFF")
	binary.LittleEndian.PutUint32(b[4:], uint32(len(b)-8))
	copy(b[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:], 16)
	binary.LittleEndian.PutUint16(b[20:], 1)
	binary.LittleEndian.PutUint16(b[22:], 2)
	binary.LittleEndian.PutUint32(b[24:], 44100)
	binary.LittleEndian.PutUint32(b[28:], 176400)
	binary.LittleEndian.PutUint16(b[32:], 4)
	binary.LittleEndian.PutUint16(b[34:], 16)
	copy(b[36:], "data")
	binary.LittleEndian.PutUint32(b[40:], uint32(len(b)-44))
	for i := 0; i < n; i++ {
		s := int16(1600 * math.Sin(float64(i)*2*math.Pi*260/44100))
		binary.LittleEndian.PutUint16(b[44+4*i:], uint16(s))
		binary.LittleEndian.PutUint16(b[46+4*i:], uint16(s))
	}
	return b
}

// Internal QA workbench reaches the local file chooser, worker argument
// boundary, verified private output, audition, and explicit no-overwrite
// save. No native picker, songs or actual speaker are needed in this fixture.
func TestLocalModelPreviewWorkbench(t *testing.T) {
	testLanguage(t, "en")
	was := crossfadeHere
	crossfadeHere = true
	defer func() { crossfadeHere = was }()
	a := newTestApp()
	a.settings = defaultSettings()
	a.modelPacks.known, a.modelPacks.mixReady, a.modelPacks.karaokeReady = true, true, true
	p := &a.localModel
	defer p.close()
	dir := t.TempDir()
	out := filepath.Join(dir, "outgoing.wav")
	in := filepath.Join(dir, "incoming.wav")
	kara := filepath.Join(dir, "karaoke.wav")
	b := fixturePreviewWAV(3)
	for _, f := range []string{out, in, kara} {
		if err := os.WriteFile(f, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	picks := []string{out, in, kara}
	p.choose = func(_ *app, title string, got func(string, error)) {
		if len(picks) == 0 {
			t.Fatal("unexpected picker")
		}
		path := picks[0]
		picks = picks[1:]
		got(path, nil)
	}
	updates := make(chan func(), 4)
	p.post = func(f func()) { updates <- f }
	var rendered string
	p.run = func(ctx context.Context, args ...string) ([]byte, error) {
		if args[0] == "mix-preview" && (len(args) != 4 || args[1] != out || args[2] != in) {
			return nil, fmt.Errorf("wrong mix request %v", args)
		}
		if args[0] == "karaoke-preview" && (len(args) != 3 || args[1] != kara) {
			return nil, fmt.Errorf("wrong karaoke request %v", args)
		}
		rendered = args[len(args)-1]
		if err := os.WriteFile(rendered, b, 0600); err != nil {
			return nil, err
		}
		if args[0] == "mix-preview" {
			return []byte(`{"ok":true,"action":"mix-preview","pack":"automix","automixReady":true,"results":{"secondsRendered":3,"overlapSeconds":1,"outgoingBpm":120,"incomingBpm":119,"mode":"Beat-aligned DJ blend (bass exchange)","modeId":"beat-blend","confidence":0.9,"planVersion":2}}`), nil
		}
		return []byte(`{"ok":true,"action":"karaoke-preview","pack":"karaoke","karaokeReady":true,"results":{"secondsAnalyzed":3,"stems":4}}`), nil
	}
	heard, stopped := 0, 0
	p.sound = func(got []byte, vol float64) (func(), error) {
		heard++
		if len(got) != len(b) || vol != .5 {
			return nil, fmt.Errorf("wrong audition")
		}
		return func() { stopped++ }, nil
	}
	destination := filepath.Join(dir, "saved.wav")
	p.save = func(_ *app, data []byte, got func(bool, error)) {
		err := writeLocalPreviewWAV(destination, data)
		got(err == nil, err)
	}
	a.openModelWorkbench(false, -1)
	v := ui.NewTester(a.view, 1500, 2500)
	v.Frame()
	if p.busy() || len(p.data) > 0 {
		t.Fatal("initial view started a preview")
	}
	click(t, v, "Choose outgoing audio")
	click(t, v, "Choose incoming audio")
	click(t, v, "Generate transition preview")
	finish := func() {
		select {
		case f := <-updates:
			f()
			v.Frame()
		case <-time.After(5 * time.Second):
			t.Fatal("worker result not received")
		}
	}
	finish()
	if p.result.Action != "mix-preview" || p.duration != 3*time.Second || len(p.data) != len(b) {
		t.Fatalf("transition not loaded: %+v", p.result)
	}
	if _, err := os.Stat(rendered); !os.IsNotExist(err) {
		t.Fatal("worker temporary preview survived")
	}
	if label, ok := v.Find("Local preview ready"); !ok || label.H > 55 {
		t.Fatalf("preview result label squeezed instead of using stacked controls: %v", label)
	}
	click(t, v, "Listen to preview")
	if heard != 1 || !p.auditioning || a.pl.Playing() {
		t.Fatal("preview was not separate from ordinary player")
	}
	click(t, v, "Stop preview")
	if stopped != 1 || p.auditioning {
		t.Fatal("preview did not stop")
	}
	click(t, v, "Save preview WAV")
	got, err := os.ReadFile(destination)
	if err != nil || len(got) != len(b) {
		t.Fatal("explicit export missing")
	}
	if writeLocalPreviewWAV(destination, b) == nil {
		t.Fatal("overwrite allowed")
	}
	saveTestFrame(t, v, "Local-AutoMix-settings-fixture.png")
	a.openModelWorkbench(true, -1)
	v.Frame()
	click(t, v, "Choose karaoke audio")
	click(t, v, "Generate karaoke preview")
	finish()
	if p.result.Action != "karaoke-preview" || p.result.Results.Stems != 4 {
		t.Fatal("karaoke result missing")
	}
	p.clear()
	v.Frame()
	if len(p.data) != 0 || p.auditioning {
		t.Fatal("preview still retained")
	}
}

// Output validation must reject incorrect audio or response mode, rather
// than handing arbitrary bytes to the Windows playback API.
func TestLocalModelPreviewWAVBoundaries(t *testing.T) {
	b := fixturePreviewWAV(1)
	if d, e := checkLocalPreviewWAV(b); e != nil || d != time.Second {
		t.Fatalf("valid fixture: %v %v", d, e)
	}
	for _, bad := range [][]byte{b[:30], b[:len(b)-2], append([]byte("OOPS"), b[4:]...)} {
		if _, e := checkLocalPreviewWAV(bad); e == nil {
			t.Fatal("malformed wave accepted")
		}
	}
	if localFileAllowed("https://example.test/a.wav") || localFileAllowed("../a.wav") {
		t.Fatal("remote/relative input accepted")
	}
	if _, _, e := parseLocalPreview([]byte(`{"ok":true,"action":"karaoke-preview","pack":"karaoke","karaokeReady":true,"results":{"secondsAnalyzed":3,"stems":4}}`), "karaoke-preview", b); e == nil {
		t.Fatal("mismatched result length accepted")
	}
}
