package app

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"strings"
)

type adaptiveSetupRequest struct {
	action, pack string
	ctx          context.Context
	result       chan adaptiveSetupResult
}

type adaptiveSetupResult struct {
	report modelReport
	err    error
}

func setupAdaptiveStartupFixture(t *testing.T) (*app, chan adaptiveSetupRequest, chan func()) {
	t.Helper()
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		t.Skip("Windows x64 local models")
	}
	before := crossfadeHere
	crossfadeHere = true
	t.Cleanup(func() { crossfadeHere = before })
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	calls := make(chan adaptiveSetupRequest, 4)
	updates := make(chan func(), 4)
	a.modelPacks.run = func(ctx context.Context, action, pack string) (modelReport, error) {
		req := adaptiveSetupRequest{action, pack, ctx, make(chan adaptiveSetupResult, 1)}
		calls <- req
		select {
		case result := <-req.result:
			return result.report, result.err
		case <-ctx.Done():
			return modelReport{}, ctx.Err()
		}
	}
	a.modelPacks.post = func(f func()) { updates <- f }
	t.Cleanup(a.modelPacks.abort)
	return a, calls, updates
}

func adaptiveSetupCall(t *testing.T, calls chan adaptiveSetupRequest, action, pack string) adaptiveSetupRequest {
	t.Helper()
	select {
	case req := <-calls:
		if req.action != action || req.pack != pack {
			t.Fatalf("unexpected model request: %s %s", req.action, req.pack)
		}
		return req
	case <-time.After(3 * time.Second):
		t.Fatal("startup model request missing")
	}
	return adaptiveSetupRequest{}
}

func adaptiveSetupFinish(t *testing.T, updates chan func()) {
	t.Helper()
	select {
	case f := <-updates:
		f()
	case <-time.After(3 * time.Second):
		t.Fatal("model setup result missing")
	}
}

func TestAdaptiveStartupInstallsOnlyMissingLocalPack(t *testing.T) {
	a, calls, updates := setupAdaptiveStartupFixture(t)
	a.prepareDefaultAdaptiveModels()
	status := adaptiveSetupCall(t, calls, "status", "")
	status.result <- adaptiveSetupResult{report: modelReport{OK: true, Action: "status"}}
	adaptiveSetupFinish(t, updates)
	install := adaptiveSetupCall(t, calls, "install", "automix")
	// Repeated startup requests cannot launch a duplicate download.
	a.prepareDefaultAdaptiveModels()
	install.result <- adaptiveSetupResult{report: modelReport{OK: true, Action: "install", Pack: "automix", AutoMixReady: true}}
	adaptiveSetupFinish(t, updates)
	a.prepareDefaultAdaptiveModels()
	if !a.modelPacks.mixReady || a.modelPacks.karaokeReady || a.modelPacks.operation != "" || !a.modelPacks.autoAttempted || len(calls) != 0 {
		t.Fatalf("unexpected setup state: %+v", a.modelPacks)
	}
	if a.settings.AdaptivePlaylist || a.localFiles.active || a.pl.Current() != nil {
		t.Fatal("startup setup touched streaming or activated a local audio source")
	}
	a.initializeLocalQueue()
	if !a.localFiles.mixEnabled {
		t.Fatal("default local mix not enabled")
	}
}

func TestAdaptiveStartupSkipsVerifiedPackAndDisabledPreference(t *testing.T) {
	a, calls, updates := setupAdaptiveStartupFixture(t)
	a.settings.LocalAdaptiveTransitionOff = true
	a.prepareDefaultAdaptiveModels()
	if a.modelPacks.operation != "" || len(calls) != 0 {
		t.Fatal("disabled preference contacted worker")
	}
	a.settings.LocalAdaptiveTransitionOff = false
	a.prepareDefaultAdaptiveModels()
	status := adaptiveSetupCall(t, calls, "status", "")
	status.result <- adaptiveSetupResult{report: modelReport{OK: true, Action: "status", AutoMixReady: true}}
	adaptiveSetupFinish(t, updates)
	if !a.modelPacks.mixReady || a.modelPacks.operation != "" || len(calls) != 0 {
		t.Fatal("verified pack should not download")
	}
}

func TestAdaptiveStartupCancelPersistsOptOutAndCanReenable(t *testing.T) {
	a, calls, updates := setupAdaptiveStartupFixture(t)
	a.prepareDefaultAdaptiveModels()
	status := adaptiveSetupCall(t, calls, "status", "")
	status.result <- adaptiveSetupResult{report: modelReport{OK: true, Action: "status"}}
	adaptiveSetupFinish(t, updates)
	install := adaptiveSetupCall(t, calls, "install", "automix")
	testLanguage(t, "en")
	a.open(route{page: pageSettings})
	a.settingsSection = settingsAdaptive
	v := ui.NewTester(a.view, 1500, 1700)
	v.Frame()
	if !strings.Contains(strings.Join(v.Texts(), " "), "Downloading and verifying") {
		t.Fatalf("automatic setup did not show progress in real settings: %q", v.Texts())
	}
	click(t, v, "Cancel")
	select {
	case <-install.ctx.Done():
	case <-time.After(3 * time.Second):
		t.Fatal("cancel did not reach child")
	}
	adaptiveSetupFinish(t, updates)
	if !a.settings.LocalAdaptiveModelDownloadOff || a.modelPacks.mixReady {
		t.Fatal("cancel was not persisted or promoted readiness")
	}
	b, err := os.ReadFile(a.settings.path)
	if err != nil {
		t.Fatal(err)
	}
	fresh, retryCalls, retryUpdates := setupAdaptiveStartupFixture(t)
	if err := json.Unmarshal(b, &fresh.settings); err != nil {
		t.Fatal(err)
	}
	fresh.prepareDefaultAdaptiveModels()
	if fresh.modelPacks.operation != "" || len(retryCalls) != 0 {
		t.Fatal("cancel did not survive restart")
	}
	fresh.setLocalAdaptiveTransition(false)
	fresh.setLocalAdaptiveTransition(true)
	if fresh.settings.LocalAdaptiveModelDownloadOff {
		t.Fatal("explicit re-enable did not clear setup opt-out")
	}
	req := adaptiveSetupCall(t, retryCalls, "status", "")
	req.result <- adaptiveSetupResult{report: modelReport{OK: true, Action: "status", AutoMixReady: true}}
	adaptiveSetupFinish(t, retryUpdates)
	if !fresh.modelPacks.mixReady {
		t.Fatal("reenable failed")
	}
}

func TestAdaptiveStartupOfflineFailureLeavesPlaybackAvailable(t *testing.T) {
	a, calls, updates := setupAdaptiveStartupFixture(t)
	a.prepareDefaultAdaptiveModels()
	status := adaptiveSetupCall(t, calls, "status", "")
	status.result <- adaptiveSetupResult{report: modelReport{OK: true, Action: "status"}}
	adaptiveSetupFinish(t, updates)
	install := adaptiveSetupCall(t, calls, "install", "automix")
	install.result <- adaptiveSetupResult{err: errors.New("offline")}
	adaptiveSetupFinish(t, updates)
	a.prepareDefaultAdaptiveModels()
	if a.modelPacks.mixReady || a.modelPacks.operation != "" || a.modelPacks.notice == "" || len(calls) != 0 ||
		a.settings.LocalAdaptiveTransitionOff || a.settings.LocalAdaptiveModelDownloadOff {
		t.Fatal("offline setup should report failure without spinning, disabling the user's preference, or claiming readiness")
	}
}
