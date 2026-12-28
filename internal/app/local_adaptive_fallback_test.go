package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
	"vinyl/internal/player"
)

func fallbackPlanFixture(mode string, confidence float64) localMixPlan {
	var p localMixPlan
	p.OK, p.Action, p.Pack, p.AutoMixReady = true, "mix-segment", "automix", true
	p.Results.PlanVersion = 2
	p.Results.ModeID = mode
	p.Results.Confidence = confidence
	p.Results.OutgoingStart = 6
	p.Results.IncomingStart = .25
	p.Results.ResumeIncoming = 2.25
	p.Results.Transition = 2
	p.Results.SecondsRendered = 2
	p.Results.Overlap = 2
	p.Results.IncomingSpeed = 1
	p.Results.EndSpeed = 1
	return p
}

func TestLocalAdaptiveFallbackPlanValidation(t *testing.T) {
	for _, tc := range []struct {
		name       string
		mode       string
		confidence float64
		change     func(*localMixPlan)
		ok         bool
	}{
		{"phrase aware", "phrase-blend", .8, nil, true},
		{"weak grid", "smooth-fallback", .1, nil, true},
		{"not shared beats", "smooth-fallback", .1, func(p *localMixPlan) { p.Results.BeatMatched = true }, false},
		{"do not change tempo", "phrase-blend", .8, func(p *localMixPlan) { p.Results.IncomingSpeed = 1.08 }, false},
		{"do not cut intro", "phrase-blend", .8, func(p *localMixPlan) { p.Results.IncomingStart = 30; p.Results.ResumeIncoming = 32 }, false},
		{"reject inconsistent resume", "smooth-fallback", .1, func(p *localMixPlan) { p.Results.ResumeIncoming = 3 }, false},
		{"not an old 18ms cut", "clean-cut", .1, nil, false},
		{"no fake phrase confidence", "phrase-blend", .1, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := fallbackPlanFixture(tc.mode, tc.confidence)
			if tc.change != nil {
				tc.change(&got)
			}
			_, clip, e := runLocalSegment(context.Background(), func(_ context.Context, args ...string) ([]byte, error) {
				if err := os.WriteFile(args[3], fixturePreviewWAV(2), 0600); err != nil {
					return nil, err
				}
				return json.Marshal(got)
			}, "selected-outgoing.wav", "selected-incoming.wav")
			if (e == nil && len(clip) > 0) != tc.ok {
				t.Fatalf("clip=%d err=%v expected %v", len(clip), e, tc.ok)
			}
		})
	}
}

func TestLocalAdaptiveFallbackPreparedAndMixing(t *testing.T) {
	prior := crossfadeHere
	crossfadeHere = true
	defer func() { crossfadeHere = prior }()
	for _, tc := range []struct {
		mode          string
		confidence    float64
		ready, mixing string
	}{
		{"phrase-blend", .8, "Phrase-aware transition ready; original tempo preserved.", "Playing phrase-aware transition at the original tempo."},
		{"smooth-fallback", .1, "Adaptive fallback ready; no reliable shared beat grid.", "Playing smooth adaptive fallback at the original tempo."},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			a := newTestApp()
			q := &a.localFiles
			q.initialize(.5)
			defer q.close()
			q.current, q.gen, q.active, q.playing, q.mixEnabled = 0, 5, true, true, true
			q.duration = 8
			f := &localFixtureTransport{files: map[int]*os.File{}, clips: map[int][]byte{}}
			q.transport = f
			d := t.TempDir()
			for i := 1; i <= 2; i++ {
				path := filepath.Join(d, fmt.Sprintf("synthetic-%d.wav", i))
				if err := os.WriteFile(path, fixturePreviewWAV(8), 0600); err != nil {
					t.Fatal(err)
				}
				q.songs = append(q.songs, localSong{id: i, path: path, duration: 8})
			}
			q.nextID = 2
			updates := make(chan func(), 4)
			q.post = func(fn func()) { updates <- fn }
			q.run = func(_ context.Context, args ...string) ([]byte, error) {
				if len(args) != 4 || args[0] != "mix-segment" || args[1] != q.songs[0].path || args[2] != q.songs[1].path {
					return nil, fmt.Errorf("wrong selected paths %v", args)
				}
				if err := os.WriteFile(args[3], fixturePreviewWAV(2), 0600); err != nil {
					return nil, err
				}
				return json.Marshal(fallbackPlanFixture(tc.mode, tc.confidence))
			}
			a.modelPacks.known, a.modelPacks.mixReady = true, true
			a.planLocalMix()
			select {
			case done := <-updates:
				done()
			case <-time.After(5 * time.Second):
				t.Fatal("missing fallback plan")
			}
			if q.mixMode != tc.mode || q.clipID != 3 || f.count("prepare") != 1 || len(f.clips) != 1 {
				t.Fatalf("fallback not adopted: %q, %q, %v", q.mixMode, q.mixStatus, f.sent)
			}
			a.localDeckEvent(player.LocalDeckEvent{Kind: "plan-ready", Gen: 5, ID: 1, Duration: 8, Playing: true})
			s, ok := a.localAdaptiveStatus()
			if !ok || s.short != "Ready" || s.detail != tc.ready {
				t.Fatalf("wrong ready status %+v", s)
			}
			a.localDeckEvent(player.LocalDeckEvent{Kind: "mixing", Gen: 5, ID: 1, Next: 2, Position: 6, Duration: 8, Playing: true})
			s, ok = a.localAdaptiveStatus()
			if !ok || s.short != "Mixing" || s.detail != tc.mixing {
				t.Fatalf("wrong mixing status %+v", s)
			}
			a.localDeckEvent(player.LocalDeckEvent{Kind: "advanced", Gen: 5, ID: 2, Position: 2.25, Duration: 8, Playing: true})
			if q.mixing || q.current != 1 || q.position != 2.25 || q.mixMode != "" || len(f.clips) != 0 || f.count("load") != 0 {
				t.Fatal("wrong fallback handoff")
			}
		})
	}
}
