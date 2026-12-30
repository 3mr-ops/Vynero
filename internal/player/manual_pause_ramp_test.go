package player

import (
	"testing"
	"time"
)

// Exercise the transport intent with a fake output, without any real audio,
// device playback or provider request. A manual pause uses a short click-free
// ramp rather than the longer startup fade; resume begins immediately.
func TestManualPauseResumeShortRamp(t *testing.T) {
	ch := make(chan func(), 16)
	p := New(func(f func()) { ch <- f })
	out := &connectTestOutput{closed: make(chan struct{})}
	p.out, p.playing = out, true
	p.fade.attach(out, 1)
	t.Cleanup(func() { p.fade.attach(nil, 0) })
	p.TogglePlay()
	if p.Playing() || !out.Playing() {
		t.Fatal("pause intent must change immediately while the short ramp finishes")
	}
	p.fade.mu.Lock()
	d := p.fade.dur
	p.fade.mu.Unlock()
	if d <= 0 || d > 50*time.Millisecond {
		t.Fatalf("manual pause ramp %v", d)
	}
	next(t, ch)
	if out.Playing() || !p.fade.silent() {
		t.Fatal("transport still active after pause ramp")
	}
	p.TogglePlay()
	if !p.Playing() || !out.Playing() {
		t.Fatal("resume did not start immediately")
	}
	p.fade.mu.Lock()
	d = p.fade.dur
	p.fade.mu.Unlock()
	if d <= 0 || d > 80*time.Millisecond {
		t.Fatalf("manual resume ramp %v", d)
	}
	if fadeIn != 260*time.Millisecond {
		t.Fatal("unrelated track startup fade was changed")
	}
	// A second immediate toggle reverses the existing ramp instead of
	// permitting an older scheduled pause to stop resumed playback.
	p.TogglePlay()
	p.TogglePlay()
	if !p.Playing() || !out.Playing() {
		t.Fatal("rapid reversal left playback paused")
	}
}
