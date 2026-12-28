package app

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// With an explicitly prepared offline native helper and pinned model cache,
// drive the same user-visible controls through actual inference, always on
// generated synthetic signals (no listening account or external audio).
func TestLocalModelPreviewActualWorker(t *testing.T) {
	worker, dir := os.Getenv("VYNERO_LOCAL_TEST_WORKER"), os.Getenv("VYNERO_LOCAL_TEST_FIXTURES")
	if worker == "" || dir == "" {
		t.Skip("requires separately prepared native worker and generated signals")
	}
	testLanguage(t, "en")
	was := crossfadeHere
	crossfadeHere = true
	defer func() { crossfadeHere = was }()
	a := newTestApp()
	a.settings = defaultSettings()
	p := &a.localModel
	defer p.close()
	run := func(ctx context.Context, args ...string) ([]byte, error) {
		return exec.CommandContext(ctx, worker, args...).Output()
	}
	first, second := filepath.Join(dir, "generated-1.wav"), filepath.Join(dir, "generated-2.wav")
	q := &a.localFiles
	defer q.close()
	// Native file picker is substituted with two original fixtures only.
	q.choose = func(_ *app, got func([]string, error)) { got([]string{first, second}, nil) }
	updates := make(chan func(), 4)
	p.post = func(f func()) { updates <- f }
	a.modelPacks.post = p.post
	a.modelPacks.run = func(ctx context.Context, action, pack string) (modelReport, error) {
		if action != "status" {
			t.Errorf("unrequested model operation %s", action)
		}
		raw, err := run(ctx, action)
		if err != nil {
			return modelReport{}, err
		}
		return parseModelReport(raw, action, pack)
	}
	p.run = run
	var captured []byte
	p.sound = func(b []byte, _ float64) (func(), error) { captured = b; return func() {}, nil }
	saved := filepath.Join(t.TempDir(), "rendered.wav")
	p.save = func(_ *app, b []byte, complete func(bool, error)) {
		err := writeLocalPreviewWAV(saved, b)
		complete(err == nil, err)
	}
	a.open(route{page: pageLocalFiles})
	v := ui.NewTester(a.view, 1200, 820)
	v.Frame()
	click(t, v, "Add music")
	click(t, v, "Add local songs")
	// Developer-only preview workbench remains directly reachable by QA,
	// never as a public playback setting or library action.
	a.openModelWorkbench(false, 0)
	v.Frame()
	if a.route.page != pageModelPreview || p.outgoing != first || p.incoming != second {
		t.Fatal("queue pair was not prepared in workbench")
	}
	finish := func() {
		select {
		case f := <-updates:
			f()
			v.Advance(time.Second)
			v.Frame()
		case <-time.After(100 * time.Second):
			t.Fatal("model preview did not complete")
		}
	}
	finish() // offline cached status, not a download
	if !a.modelPacks.mixReady || !a.modelPacks.karaokeReady {
		t.Fatal("cached models were not detected")
	}
	click(t, v, "Generate transition preview")
	finish()
	if p.result.Results.ModeID != "beat-blend" || p.result.Results.OutgoingBPM < 115 || p.result.Results.OutgoingBPM > 125 || p.duration < 2*time.Second || len(p.data) == 0 {
		t.Fatalf("genuine transition missing: %+v, %s", p.result, p.notice)
	}
	t.Logf("Real model preview: %s, tempo %.1f to %.1f BPM, %v clip, %.1fs overlap", p.result.Results.Mode, p.result.Results.OutgoingBPM, p.result.Results.IncomingBPM, p.duration, p.result.Results.OverlapSeconds)
	saveTestFrame(t, v, "Local-AutoMix-actual-model-result.png")
	click(t, v, "Listen to preview")
	if len(captured) == 0 || !p.auditioning {
		t.Fatal("listen did not receive model-generated audio")
	}
	click(t, v, "Stop preview")
	click(t, v, "Save preview WAV")
	if info, e := os.Stat(saved); e != nil || info.Size() != int64(len(captured)) {
		t.Fatal("export did not save model output")
	}
	a.back()
	v.Advance(time.Second)
	v.Frame()
	a.openModelWorkbench(true, 0)
	v.Frame()
	if p.karaoke != first {
		t.Fatal("selected karaoke track was not prefilled")
	}

	click(t, v, "Generate karaoke preview")
	finish()
	if p.result.Action != "karaoke-preview" || p.result.Results.Stems != 4 || len(p.data) == 0 {
		t.Fatalf("genuine stem output missing: %+v, %s", p.result, p.notice)
	}
	t.Logf("Real karaoke preview: %d stems, %v clip", p.result.Results.Stems, p.duration)
	saveTestFrame(t, v, "Local-Karaoke-actual-model-result.png")
	instrumental := append([]byte(nil), p.data...)
	click(t, v, "Vocals only")
	if !p.vocalsOnly || len(p.data) != 0 {
		t.Fatal("stem selector did not clear previous render")
	}
	click(t, v, "Generate karaoke preview")
	finish()
	if p.result.Results.OutputStem != "vocals" || len(p.data) == 0 || bytes.Equal(instrumental, p.data) {
		t.Fatalf("vocals output was not distinct from accompaniment: %s", p.notice)
	}
	t.Logf("Vocals and accompaniment rendered distinct PCM: %d bytes each", len(p.data))

}
