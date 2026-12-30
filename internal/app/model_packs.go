package app

import (
	"context"
	"encoding/json"
	"fmt"
	"runtime"
	"time"

	"github.com/egoist/mygo/ui"

	"vinyl/internal/l10n"
)

type modelMetrics struct {
	BeatCount       int     `json:"beatCount"`
	DownbeatCount   int     `json:"downbeatCount"`
	BPM             float64 `json:"bpm"`
	VocalMax        float64 `json:"vocalMax"`
	Stems           int     `json:"stems"`
	SecondsAnalyzed float64 `json:"secondsAnalyzed"`
	VocalRMS        float64 `json:"vocalRMS"`
	InstrumentalRMS float64 `json:"instrumentalRMS"`
	ElapsedMs       float64 `json:"elapsedMs"`
}
type modelReport struct {
	OK           bool          `json:"ok"`
	Action       string        `json:"action"`
	Pack         string        `json:"pack"`
	AutoMixReady bool          `json:"automixReady"`
	KaraokeReady bool          `json:"karaokeReady"`
	Message      string        `json:"message"`
	Results      *modelMetrics `json:"results,omitempty"`
}

func parseModelReport(data []byte, action, pack string) (modelReport, error) {
	var r modelReport
	if err := json.Unmarshal(data, &r); err != nil {
		return r, err
	}
	if r.Action != action || (action != "status" && r.Pack != pack) {
		return r, fmt.Errorf("response did not match request")
	}
	if !r.OK {
		return r, fmt.Errorf("model command failed")
	}
	if action == "install" && ((pack == "automix" && !r.AutoMixReady) || (pack == "karaoke" && !r.KaraokeReady)) {
		return r, fmt.Errorf("model pack not verified")
	}
	if action == "test" {
		if (pack == "automix" && !r.AutoMixReady) || (pack == "karaoke" && !r.KaraokeReady) {
			return r, fmt.Errorf("test pack not verified")
		}
		if r.Results == nil || r.Results.SecondsAnalyzed <= 0 || r.Results.ElapsedMs < 0 {
			return r, fmt.Errorf("missing test metrics")
		}
		if pack == "karaoke" && (r.Results.Stems != 4 || r.Results.VocalRMS < 0 || r.Results.InstrumentalRMS < 0) {
			return r, fmt.Errorf("missing four separated stems")
		}
		if pack == "automix" && (r.Results.BeatCount <= 0 || r.Results.BPM <= 0 || r.Results.DownbeatCount < 0 || r.Results.VocalMax < 0) {
			return r, fmt.Errorf("missing beat analysis")
		}
	}
	return r, nil
}

// modelPackState belongs to the UI thread. The worker runs on its own
// goroutine and only returns status; it cannot change playback or settings.
type modelPackState struct {
	known, mixReady, karaokeReady bool
	operation, pack               string
	cancel                        context.CancelFunc
	cancelling                    bool
	automatic, autoAttempted      bool
	notice                        string
	mixTest, karaokeTest          *modelMetrics
	// Substituted by the offscreen input test; normal execution is always
	// through the sibling worker, in a cancellable child process.
	run  func(context.Context, string, string) (modelReport, error)
	post func(func())
}

func (m *modelPackState) ready(pack string) bool {
	if pack == "automix" {
		return m.mixReady
	}
	return m.karaokeReady
}
func (m *modelPackState) tested(pack string) *modelMetrics {
	if pack == "automix" {
		return m.mixTest
	}
	return m.karaokeTest
}
func (m *modelPackState) abort() {
	if m.cancel != nil {
		m.cancelling = true
		m.cancel()
	}
}
func (a *app) modelCommand(action, pack string) {
	a.startModelCommand(action, pack, false)
}

// First launch checks cached files without touching media. If the default-on
// local feature has no verified pack, download its pinned models in the
// existing cancellable worker. At most one automatic attempt per session;
// failure leaves local playback usable and exposes the manual retry controls.
func (a *app) prepareDefaultAdaptiveModels() {
	m, q := &a.modelPacks, &a.localFiles
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" || !crossfadeHere ||
		a.quitting || a.settings.LocalAdaptiveTransitionOff || a.settings.LocalAdaptiveModelDownloadOff ||
		m.autoAttempted || m.operation != "" || a.localModel.processing || q.planning || q.mixWorkerRunning ||
		q.karaoke.busy() || (a.win == nil && m.run == nil) {
		return
	}
	m.autoAttempted = true
	if m.known {
		if !m.mixReady {
			a.startModelCommand("install", "automix", true)
		}
		return
	}
	q.mixProbeRequested = true
	a.startModelCommand("status", "", true)
}

// A deliberate Cancel, unlike closing the app or an offline timeout, opts
// out of automatic fetching on subsequent launches. Manual installation and
// the existing local-feature toggle are still available.
func (a *app) cancelModelOperation() {
	m := &a.modelPacks
	if m.automatic {
		a.settings.LocalAdaptiveModelDownloadOff = true
		a.settings.save()
	}
	m.abort()
}

func (a *app) startModelCommand(action, pack string, automatic bool) {
	m := &a.modelPacks
	if m.operation != "" || a.localModel.processing || (a.localFiles.planning || a.localFiles.mixWorkerRunning || a.localFiles.karaoke.busy()) {
		return
	}
	if action != "status" && ((pack != "automix" && pack != "karaoke") || (action != "install" && action != "test")) {
		return
	}
	if action == "test" && !m.ready(pack) {
		return
	}
	if action == "install" && m.ready(pack) {
		return
	}
	limit := 20 * time.Second
	if action == "install" {
		limit = 10 * time.Minute
	}
	if action == "test" {
		limit = 2 * time.Minute
	}
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	m.operation, m.pack, m.cancel, m.notice, m.cancelling = action, pack, cancel, "", false
	m.automatic = automatic
	run := m.run
	if run == nil {
		run = invokeModelPack
	}
	post := m.post
	if post == nil {
		post = a.post
	}
	go func() {
		r, err := run(ctx, action, pack)
		cancelled, timedOut := ctx.Err() == context.Canceled, ctx.Err() == context.DeadlineExceeded
		cancel()
		post(func() {
			// Cancel never promotes a late success.
			cancelled = cancelled || m.cancelling
			m.operation, m.pack, m.cancel, m.cancelling = "", "", nil, false
			m.automatic = false
			if cancelled || timedOut || err != nil {
				m.known, m.mixReady, m.karaokeReady = false, false, false
				m.mixTest, m.karaokeTest = nil, nil
				switch {
				case cancelled:
					m.notice = "Model operation cancelled. Check installation status before retrying."
				case timedOut:
					m.notice = "Model operation timed out. Check installation status before retrying."
				default:
					m.notice = "Model operation did not complete. Check that the model worker is beside this test app, and retry."
				}
				// Turning off, then explicitly back on while cancellation is
				// pending, starts one new setup after the old child has stopped.
				if automatic && cancelled && !m.autoAttempted {
					a.prepareDefaultAdaptiveModels()
				}
				return
			}
			m.known, m.mixReady, m.karaokeReady = true, r.AutoMixReady, r.KaraokeReady
			if !m.mixReady {
				m.mixTest = nil
			}
			if !m.karaokeReady {
				m.karaokeTest = nil
			}
			if action == "test" {
				if pack == "automix" {
					m.mixTest = r.Results
				} else {
					m.karaokeTest = r.Results
				}
			}
			m.notice = ""
			if automatic && action == "status" && !m.mixReady && !a.quitting &&
				!a.settings.LocalAdaptiveTransitionOff && !a.settings.LocalAdaptiveModelDownloadOff {
				a.startModelCommand("install", "automix", true)
			}
			a.planLocalMix()
		})
	}()
}

func (a *app) modelPackDescription(pack string) string {
	m := &a.modelPacks
	var status string
	if m.operation != "" && (m.pack == pack || m.operation == "status") {
		switch {
		case m.cancelling:
			status = l10n.T("Cancelling model operation…")
		case m.operation == "status":
			status = l10n.T("Checking downloaded files…")
		case m.operation == "install":
			status = l10n.T("Downloading and verifying…")
		case m.operation == "test":
			status = l10n.T("Running synthetic test…")
		}
	} else if !m.known {
		status = l10n.T("Installation status not checked")
	} else if m.ready(pack) {
		status = l10n.T("Verified and ready for local tests")
	} else {
		status = l10n.T("Not installed")
	}
	if t := m.tested(pack); t != nil && m.operation == "" {
		if pack == "automix" {
			status += "\n" + fmt.Sprintf(l10n.T("Synthetic check: %.1f BPM · %d beats · %d downbeats · %.1f seconds analyzed"), t.BPM, t.BeatCount, t.DownbeatCount, t.SecondsAnalyzed)
		} else {
			status += "\n" + fmt.Sprintf(l10n.T("Synthetic check: %d stems · vocals RMS %.3f · accompaniment RMS %.3f · %.1f seconds analyzed"), t.Stems, t.VocalRMS, t.InstrumentalRMS, t.SecondsAnalyzed)
		}
	}
	if !m.ready(pack) && m.operation == "" {
		if pack == "automix" {
			status += "\n" + l10n.T("32.2 MB model download; first pack also downloads a shared 13.5 MB runtime.")
		} else {
			status += "\n" + l10n.T("26.8 MB model download; first pack also downloads a shared 13.5 MB runtime.")
		}
	}

	return status
}

// Painting a panel does not start commands. Local Adaptive Transition alone
// has a separate startup bootstrap; Karaoke remains an explicit installation.
func (a *app) modelPackRows(c *ui.Context, row func(string, string, func())) {
	m := &a.modelPacks
	row(l10n.T("Optional audio models"), l10n.T("Download CPU models for local beat analysis and four-stem separation tests. No provider songs are accessed. These tests are separate from Automatic endings and do not enable streaming karaoke."), func() {
		if motionButton(c.Key("models-check"), l10n.T("Check model status")).Disabled(m.operation != "" || a.localModel.processing || (a.localFiles.planning || a.localFiles.mixWorkerRunning || a.localFiles.karaoke.busy())).Clicked() {
			a.modelCommand("status", "")
		}
	})
	for _, p := range []struct{ id, title, download, test string }{{"automix", "Adaptive Transition model pack", "Download Adaptive Transition models", "Test Adaptive Transition models"}, {"karaoke", "Karaoke model pack", "Download karaoke models", "Test karaoke models"}} {
		id, title := p.id, p.title
		row(l10n.T(title), a.modelPackDescription(id), func() {
			ui.Row(c).Gap(6).Wrap().Children(func() {
				if m.operation != "" && m.pack == id {
					if motionButton(c.Key("models-cancel-"+id), l10n.T("Cancel")).Disabled(m.cancelling).Clicked() {
						a.cancelModelOperation()
					}
				} else {
					if m.ready(id) {
						if motionButton(c.Key("models-test-"+id), l10n.T(p.test)).Disabled(m.operation != "" || a.localModel.processing || (a.localFiles.planning || a.localFiles.mixWorkerRunning || a.localFiles.karaoke.busy())).Clicked() {
							a.modelCommand("test", id)
						}
					} else {
						if motionButton(c.Key("models-install-"+id), l10n.T(p.download)).Disabled(m.operation != "" || a.localModel.processing || (a.localFiles.planning || a.localFiles.mixWorkerRunning || a.localFiles.karaoke.busy())).Clicked() {
							a.modelCommand("install", id)
						}
					}
				}
			})
		})
	}
	if m.operation == "status" {
		row(l10n.T("Model files"), l10n.T("Checking downloaded files…"), func() {
			if motionButton(c.Key("models-cancel-check"), l10n.T("Cancel")).Disabled(m.cancelling).Clicked() {
				a.cancelModelOperation()
			}
		})
	}
	if m.notice != "" {
		row(l10n.T("Model files"), l10n.T(m.notice), func() {})
	}
}
