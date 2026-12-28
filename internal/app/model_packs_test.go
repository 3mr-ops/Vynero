package app

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The live settings page must require an explicit action before contacting
// the worker. Installing and testing update readiness from its result,
// and cancelling cannot promote a successful result that raced the cancel.
func TestModelPacksPlaybackUI(t *testing.T) {
	testLanguage(t, "en")
	was := crossfadeHere
	crossfadeHere = true
	defer func() { crossfadeHere = was }()
	a := newTestApp()
	a.settings = defaultSettings()
	a.open(route{page: pageSettings})
	a.settingsSection = settingsAudio
	type request struct {
		ctx          context.Context
		action, pack string
		reply        chan modelReport
	}
	calls := make(chan request, 1)
	updates := make(chan func(), 1)
	a.modelPacks.run = func(ctx context.Context, action, pack string) (modelReport, error) {
		req := request{ctx: ctx, action: action, pack: pack, reply: make(chan modelReport, 1)}
		calls <- req
		select {
		case r := <-req.reply:
			return r, nil
		case <-ctx.Done():
			return modelReport{}, ctx.Err()
		}
	}
	a.modelPacks.post = func(f func()) { updates <- f }
	defer a.modelPacks.abort()
	v := ui.NewTester(a.view, 1500, 1700)
	v.Frame()
	if a.modelPacks.operation != "" {
		t.Fatal("drawing settings started a model task")
	}
	saveTestFrame(t, v, "AutoMix-models-before.png")
	call := func(action, pack string) request {
		t.Helper()
		select {
		case r := <-calls:
			if r.action != action || r.pack != pack {
				t.Fatalf("request %v", r)
			}
			return r
		case <-time.After(2 * time.Second):
			t.Fatal("worker request missing")
		}
		return request{}
	}
	finish := func() {
		t.Helper()
		select {
		case f := <-updates:
			f()
			v.Frame()
		case <-time.After(2 * time.Second):
			t.Fatal("worker result missing")
		}
	}
	click(t, v, "Check model status")
	req := call("status", "")
	req.reply <- modelReport{OK: true, Action: "status"}
	finish()
	if !a.modelPacks.known || a.modelPacks.mixReady {
		t.Fatal("readiness incorrect")
	}
	click(t, v, "Download Adaptive Transition models")
	req = call("install", "automix")
	if a.modelPacks.operation != "install" || a.modelPacks.pack != "automix" {
		t.Fatal("no progress state")
	}
	req.reply <- modelReport{OK: true, Action: "install", Pack: "automix", AutoMixReady: true}
	finish()
	if !a.modelPacks.mixReady || a.modelPacks.karaokeReady {
		t.Fatal("wrong pack marked ready")
	}
	click(t, v, "Test Adaptive Transition models")
	req = call("test", "automix")
	req.reply <- modelReport{OK: true, Action: "test", Pack: "automix", AutoMixReady: true, Results: &modelMetrics{BPM: 121.3, BeatCount: 16, DownbeatCount: 4, SecondsAnalyzed: 8, ElapsedMs: 314}}
	finish()
	if t1 := a.modelPacks.mixTest; t1 == nil || t1.BPM != 121.3 {
		t.Fatal("test result lost")
	}
	// Save the genuine UI with fixture data explicitly distinguished from
	// a real runtime result by the screenshot filename.
	saveTestFrame(t, v, "AutoMix-models-fixture-status.png")
	click(t, v, "Download karaoke models")
	req = call("install", "karaoke")
	click(t, v, "Cancel")
	select {
	case <-req.ctx.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("cancel didn't reach worker")
	}
	finish()
	if a.modelPacks.karaokeReady || a.modelPacks.operation != "" || a.modelPacks.known || a.modelPacks.notice == "" {
		t.Fatal("cancel promoted unverified pack")
	}
}

// A corrupt/failed worker response or a response to a different operation
// must never count as a valid installation or inference.
func TestModelPackProtocol(t *testing.T) {
	for _, tc := range []struct {
		body, action, pack string
		ok                 bool
	}{
		{`{"ok":true,"action":"status","automixReady":true}`, "status", "", true},
		{`{"ok":true,"action":"status","automixReady":true}`, "install", "automix", false},
		{`{"ok":true,"action":"install","pack":"karaoke","automixReady":true}`, "install", "automix", false},
		{`{"ok":true,"action":"install","pack":"automix","automixReady":false}`, "install", "automix", false},
		{`{"ok":true,"action":"test","pack":"automix","automixReady":true,"results":{"secondsAnalyzed":8,"bpm":120,"beatCount":16}}`, "test", "automix", true},
		{`{"ok":true,"action":"test","pack":"karaoke","karaokeReady":true,"results":{"secondsAnalyzed":1,"stems":1}}`, "test", "karaoke", false},
		{`{"ok":true,"action":"test","pack":"karaoke","karaokeReady":true,"results":{"secondsAnalyzed":1,"stems":4}}`, "test", "karaoke", true},
		{`{"ok":false,"action":"status"}`, "status", "", false},
	} {
		t.Run(fmt.Sprintf("%s/%s/%v", tc.action, tc.pack, tc.ok), func(t *testing.T) {
			_, err := parseModelReport([]byte(tc.body), tc.action, tc.pack)
			if (err == nil) != tc.ok {
				t.Fatalf("response parsed incorrectly: %v", err)
			}
		})
	}
}
