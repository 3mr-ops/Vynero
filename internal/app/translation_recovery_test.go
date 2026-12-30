package app

import (
	"context"
	"errors"
	"testing"
	"time"
	"vinyl/internal/player"
)

func TestTranslationStartupTimeoutReapsOwnedWorker(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	worker, stop := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() { <-worker.Done(); done <- worker.Err() }()
	err := waitTranslationWorker(ctx, done, stop, 20*time.Millisecond, time.Millisecond, func(context.Context) bool { return false }, func() { t.Error("never-ready worker reported ready") })
	if !errors.Is(err, errTranslationStartupTimeout) || worker.Err() != context.Canceled {
		t.Fatalf("timeout did not cancel and reap worker: %v, %v", err, worker.Err())
	}
}

func TestTranslationHealthyWorkerOutlivesStartupDeadline(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	worker, stop := context.WithCancel(ctx)
	defer stop()
	done := make(chan error, 1)
	go func() { <-worker.Done(); done <- worker.Err() }()
	ready, result := make(chan struct{}), make(chan error, 1)
	go func() {
		result <- waitTranslationWorker(ctx, done, stop, 100*time.Millisecond, time.Millisecond, func(context.Context) bool { return true }, func() { close(ready) })
	}()
	select {
	case <-ready:
	case <-time.After(time.Second):
		t.Fatal("worker never became ready")
	}
	select {
	case err := <-result:
		t.Fatalf("ready worker was stopped by startup deadline: %v", err)
	case <-time.After(150 * time.Millisecond):
	}
	cancel()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("worker not reaped after cancel")
	}
}

func TestTranslationFailureRemainsVisibleInSettings(t *testing.T) {
	if !bundledTranslationSupported {
		t.Skip("no bundled runtime")
	}
	a, _, _ := playingApp()
	a.settings.LyricsLanguage, a.settings.LyricsEndpoint = "ar", player.BundledTranslationURL
	a.translationSetup = translationStartupTimeout
	a.translationLifecycle = &bundledTranslationLifecycle{failed: true}
	// Settings replaces the Now Playing pane. The original implementation
	// threw away the failure here, preventing a meaningful Retry action.
	a.win = nil
	a.syncTranslationDemand()
	if !a.translationLifecycle.failed || a.translationSetup != translationStartupTimeout {
		t.Fatalf("failure erased on entering Settings: %t / %q", a.translationLifecycle.failed, a.translationSetup)
	}
	a.settings.LyricsLanguage = "off"
	a.syncTranslationDemand()
	if a.translationLifecycle.failed || a.translationSetup != "" {
		t.Fatal("disabling translation should clear stale failure")
	}
}
