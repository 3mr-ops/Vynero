package app

import (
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
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	status, err := run(ctx, "status")
	cancel()
	if err != nil {
		t.Fatal(err)
	}
	r, err := parseModelReport(status, "status", "")
	if err != nil || !r.AutoMixReady || !r.KaraokeReady {
		t.Fatal("verified models not ready")
	}
	a.modelPacks.known, a.modelPacks.mixReady, a.modelPacks.karaokeReady = true, r.AutoMixReady, r.KaraokeReady
	first, second := filepath.Join(dir, "generated-1.wav"), filepath.Join(dir, "generated-2.wav")
	picks := []string{first, second, first}
	p.choose = func(_ *app, _ string, got func(string, error)) {
		if len(picks) == 0 {
			t.Fatal("unexpected picker")
		}
		path := picks[0]
		picks = picks[1:]
		got(path, nil)
	}
	updates := make(chan func(), 4)
	p.post = func(f func()) { updates <- f }
	p.run = run
	a.open(route{page: pageSettings})
	a.settingsSection = settingsAudio
	v := ui.NewTester(a.view, 1500, 2500)
	v.Frame()
	finish := func() {
		select {
		case f := <-updates:
			f()
			v.Frame()
		case <-time.After(100 * time.Second):
			t.Fatal("model preview did not complete")
		}
	}
	click(t, v, "Choose outgoing audio")
	click(t, v, "Choose incoming audio")
	click(t, v, "Generate AutoMix preview")
	finish()
	if p.result.Results.Mode != "beat-aligned, vocal-aware" || p.result.Results.OutgoingBPM < 115 || p.result.Results.OutgoingBPM > 125 || p.duration < 2*time.Second || len(p.data) == 0 {
		t.Fatalf("genuine transition missing: %+v, %s", p.result, p.notice)
	}
	t.Logf("Real model preview: %s, tempo %.1f to %.1f BPM, %v clip, %.1fs overlap", p.result.Results.Mode, p.result.Results.OutgoingBPM, p.result.Results.IncomingBPM, p.duration, p.result.Results.OverlapSeconds)
	saveTestFrame(t, v, "Local-AutoMix-actual-model-result.png")
	click(t, v, "Choose karaoke audio")
	click(t, v, "Generate karaoke preview")
	finish()
	if p.result.Action != "karaoke-preview" || p.result.Results.Stems != 4 || len(p.data) == 0 {
		t.Fatalf("genuine stem output missing: %+v, %s", p.result, p.notice)
	}
	t.Logf("Real karaoke preview: %d stems, %v clip", p.result.Results.Stems, p.duration)
	saveTestFrame(t, v, "Local-Karaoke-actual-model-result.png")
}
