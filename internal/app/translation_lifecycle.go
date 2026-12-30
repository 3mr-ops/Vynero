package app

import (
	"context"
	"errors"
	"io/fs"
	"strings"
	"time"

	"github.com/egoist/mygo"

	"vinyl/internal/player"
)

type translationCycle struct {
	cancel context.CancelFunc
	m2m    bool
}

type bundledTranslationLifecycle struct {
	assets               fs.FS
	cycle                *translationCycle
	ready, failed        bool
	installing           bool
	installCancel        context.CancelFunc
	installNote          string
	bundledInstalling    bool
	bundledInstallCancel context.CancelFunc
	bundledInstallNote   string
	lastM2M              bool
	// Optional launcher seam for deterministic lifecycle tests. Production
	// uses beginBundledTranslation and its owned process tree.
	launch func(bool)
}

type lyricSurfaceDemand struct{ main, desktop, mini bool }

func (s lyricSurfaceDemand) wantsTranslation(enabled, song bool) bool {
	return enabled && song && (s.main || s.desktop || s.mini)
}

func shownLyricsWindow(w *mygo.Window) bool {
	return w != nil && w.IsVisible() && !w.IsMinimized()
}

func (a *app) syncTranslationDemand() {
	tr := a.translationLifecycle
	if tr == nil || a.pl == nil {
		return
	}
	mainLyrics := false
	if a.nowPlaying && shownLyricsWindow(a.win) {
		mainLyrics = a.npPane == paneLyrics || a.npPane == paneStage
		// Theater replaces those panes; only its optional captions use lyrics.
		if a.theater() {
			mainLyrics = a.settings.MVLyrics
		}
	}
	surfaces := lyricSurfaceDemand{
		main:    mainLyrics,
		desktop: a.desk != nil && a.desk.shown && a.settings.DeskUnder == "" && a.settings.deskStyle().under,
		mini:    a.settings.MiniVisible && a.miniExpanded && a.miniPage == miniLyrics && shownLyricsWindow(a.mini),
	}
	track := a.pl.Current()
	wanted := !a.quitting && !a.localPresentationActive() && surfaces.wantsTranslation(a.translationEnabled(), track != nil && !track.Episode)
	endpoint := strings.TrimRight(strings.TrimSpace(a.settings.lyricsOptions().Endpoint), "/")
	m2m := endpoint == player.M2MTranslationURL
	if m2m != tr.lastM2M {
		tr.failed = false
		a.translationSetup = ""
		tr.lastM2M = m2m
	}
	managed := managedTranslationEndpoint(endpoint)
	local := bundledTranslationSupported && managed
	workerWanted := wanted && local && a.pl.NeedsManagedLyricsTranslation()
	// Preserve the visible-surface demand in Player even after a worker
	// finishes. Ending only its readiness must not reset a completed attempt
	// or start translating the same lyrics again.
	if !workerWanted || (tr.cycle != nil && tr.cycle.m2m != m2m) {
		if tr.cycle != nil {
			tr.cycle.cancel()
		}
		tr.ready = false
		// Navigating to Settings must not erase the failure or immediately
		// retry a missing or hanging worker every time the page changes.
		if !local || !a.translationEnabled() {
			tr.failed = false
			a.translationSetup = ""
		} else if !tr.failed {
			a.translationSetup = ""
		}
	}
	if wanted && managed && !bundledTranslationSupported {
		a.translationSetup = "Offline translation could not start."
	}
	if wanted && local && !m2m && tr.bundledInstalling {
		a.translationSetup = "Setting up offline lyrics translation."
	}
	a.pl.SetLyricsTranslationDemand(wanted, !managed || tr.ready)
	if workerWanted && tr.cycle == nil && !tr.failed && (m2m || !tr.bundledInstalling) {
		if tr.launch != nil {
			tr.launch(m2m)
		} else {
			a.beginBundledTranslation(tr, m2m)
		}
	}
}

func (a *app) beginBundledTranslation(tr *bundledTranslationLifecycle, m2m bool) {
	ctx, cancel := context.WithCancel(context.Background())
	cycle := &translationCycle{cancel: cancel, m2m: m2m}
	tr.cycle = cycle
	a.translationSetup = "Starting offline lyrics translation."
	go func() {
		status := func(message string, ready bool) {
			mygo.RunOnMain(func() {
				if a.translationLifecycle != tr || tr.cycle != cycle || ctx.Err() != nil {
					return
				}
				a.translationSetup, tr.ready = message, ready
				a.redraw()
			})
		}
		if m2m {
			runM2MTranslation(ctx, status)
		} else {
			runBundledTranslation(ctx, tr.assets, status)
		}
		mygo.RunOnMain(func() {
			if a.translationLifecycle != tr || tr.cycle != cycle {
				return
			}
			tr.cycle, tr.ready = nil, false
			// A quick off/on waits for the canceled job before starting
			// its replacement. A server failure does not spawn a loop.
			tr.failed = ctx.Err() == nil
			cancel()
			a.redraw()
		})
	}()
}

func (a *app) stopTranslation() {
	if tr := a.translationLifecycle; tr != nil {
		if tr.cycle != nil {
			tr.cycle.cancel()
		}
		if tr.installCancel != nil {
			tr.installCancel()
		}
		if tr.bundledInstallCancel != nil {
			tr.bundledInstallCancel()
		}
	}
	a.translationLifecycle = nil
	if a.pl != nil {
		a.pl.SetLyricsTranslationDemand(false, false)
	}
}

const (
	translationSetupRequired  = "Offline translation needs setup. Open Settings > Lyrics and choose Download offline translation."
	translationStartupTimeout = "Offline translation startup timed out. Retry in Settings."
	translationSetupFailed    = "Offline translation setup could not finish. Details are in translation.log."
	translationSetupReady     = "Offline translation is ready."
)

var errTranslationStartupTimeout = errors.New("translation worker startup deadline exceeded")

// An explicit download is allowed to finish while Settings is visible. A
// freshly installed app never silently downloads an offline runtime merely
// because Arabic translation is the default.
func (a *app) setupOfflineTranslation() {
	tr := a.translationLifecycle
	if tr == nil || tr.bundledInstalling || tr.cycle != nil {
		return
	}
	tr.bundledInstalling = true
	tr.bundledInstallNote = "Setting up offline lyrics translation."
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	tr.bundledInstallCancel = cancel
	go func() {
		defer cancel()
		err := prepareBundledTranslation(ctx, tr.assets)
		mygo.RunOnMain(func() {
			if a.translationLifecycle != tr {
				return
			}
			tr.bundledInstalling = false
			tr.bundledInstallCancel = nil
			if err != nil {
				tr.bundledInstallNote = translationSetupFailed
				if !tr.lastM2M {
					tr.failed, a.translationSetup = true, translationSetupFailed
				}
			} else {
				tr.bundledInstallNote = translationSetupReady
				if !tr.lastM2M {
					tr.failed, a.translationSetup = false, ""
				}
			}
			a.redraw()
		})
	}()
}

func (a *app) retryOfflineTranslation() {
	tr := a.translationLifecycle
	if tr == nil || tr.cycle != nil || tr.bundledInstalling {
		return
	}
	tr.failed, a.translationSetup = false, ""
	a.redraw()
}

// waitTranslationWorker bounds only startup, not the healthy worker lifetime.
// A timeout or cancellation reaps our own process tree and waits for cleanup.
func waitTranslationWorker(ctx context.Context, done <-chan error, cancel context.CancelFunc, timeout, cadence time.Duration, probe func(context.Context) bool, ready func()) error {
	startup := time.NewTimer(timeout)
	defer startup.Stop()
	tick := time.NewTicker(cadence)
	defer tick.Stop()
	stop := func() { cancel(); <-done }
	for {
		select {
		case <-ctx.Done():
			stop()
			return ctx.Err()
		case err := <-done:
			return err
		case <-startup.C:
			stop()
			return errTranslationStartupTimeout
		case <-tick.C:
			if probe(ctx) {
				if ctx.Err() != nil {
					stop()
					return ctx.Err()
				}
				startup.Stop()
				ready()
				select {
				case <-ctx.Done():
					stop()
					return ctx.Err()
				case err := <-done:
					return err
				}
			}
		}
	}
}

func (a *app) watchLyricsWindow(w *mygo.Window) {
	w.OnShow(a.syncTranslationDemand)
	w.OnHide(a.syncTranslationDemand)
	w.OnMinimize(a.syncTranslationDemand)
	w.OnRestore(a.syncTranslationDemand)
}
