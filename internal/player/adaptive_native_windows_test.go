//go:build windows

package player

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// Opt-in QA on generated percussion fixtures only. Uses the same isolated
// native model process, local file capability server, and actual muted WebView2
// media elements as production, rather than a simulated mixing event.
func TestLocalAdaptiveNativeRenderer(t *testing.T) {
	worker, fixtures := os.Getenv("VYNERO_LOCAL_TEST_WORKER"), os.Getenv("VYNERO_LOCAL_TEST_FIXTURES")
	if os.Getenv("VYNERO_KARAOKE_NATIVE") != "1" || worker == "" || fixtures == "" {
		t.Skip("requires explicit native QA, cached models, and generated fixture directory")
	}
	first, second := filepath.Join(fixtures, "generated-1.wav"), filepath.Join(fixtures, "generated-2.wav")
	clip := filepath.Join(t.TempDir(), "transition.wav")
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	raw, e := exec.CommandContext(ctx, worker, "mix-segment", first, second, clip).Output()
	if e != nil {
		t.Fatalf("real model failed: %v", e)
	}
	var plan struct {
		OK      bool
		Results struct {
			BeatMatched                                                            bool
			Confidence                                                             float64
			ModeID                                                                 string
			ClipStartOutgoingSeconds, ClipResumeIncomingSeconds, TransitionSeconds float64
		}
	}
	if json.Unmarshal(raw, &plan) != nil || !plan.OK || !plan.Results.BeatMatched || plan.Results.ModeID != "beat-blend" || plan.Results.Confidence < .55 || plan.Results.TransitionSeconds < 2 {
		t.Fatalf("no reliable synthetic beat blend: %s", raw)
	}
	r := plan.Results
	t.Logf("Real model: starts %.2f sec, resumes %.2f sec, overlap %.2f sec, confidence %.2f", r.ClipStartOutgoingSeconds, r.ClipResumeIncomingSeconds, r.TransitionSeconds, r.Confidence)
	d, e := NewLocalDeck(nil)
	if e != nil {
		t.Fatal(e)
	}
	defer d.Close()
	for i, path := range []string{first, second, clip} {
		f, e := os.Open(path)
		if e != nil {
			t.Fatal(e)
		}
		if e = d.RegisterFile(i+1, f); e != nil {
			f.Close()
			t.Fatal(e)
		}
	}
	select {
	case <-d.ready:
	case <-time.After(20 * time.Second):
		t.Fatal("native renderer not ready")
	}
	wait := func(js string) {
		t.Helper()
		deadline := time.Now().Add(14 * time.Second)
		for time.Now().Before(deadline) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			v, e := d.win.Page().EvalContext(ctx, js)
			cancel()
			if e != nil {
				t.Fatal(e)
			}
			if v == true {
				return
			}
			time.Sleep(45 * time.Millisecond)
		}
		t.Fatalf("condition did not reach: %s", js)
	}
	d.Send("volume", 0)
	d.Send("load", 1, 1, 0, true)
	wait("!!(base && base.currentTime>.1 && !base.paused)")
	d.Send("prepare", 1, 1, 2, 3, r.ClipStartOutgoingSeconds, r.ClipResumeIncomingSeconds, r.TransitionSeconds)
	wait("!!(plan && plan.ready)")
	d.Send("seek", 1, r.ClipStartOutgoingSeconds-1, true)
	wait("!!(plan && plan.ready && !base.seeking)")
	d.Send("seek", 1, r.ClipStartOutgoingSeconds+.65, true)
	wait("!!(mixing && plan && plan.clip.currentTime>.6 && !plan.clip.paused)")
	t.Log("Native renderer played the actual generated DJ clip after a seek")
	wait("!!(id===2 && !mixing && !plan && base && !base.paused)")
	t.Log("Native renderer adopted the incoming original at its planned resume cue")
}
