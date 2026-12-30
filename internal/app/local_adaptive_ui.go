package app

import (
	"time"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/l10n"
	"vinyl/internal/player"
)

const adaptiveReadinessTitle = "Adaptive Transition model pack"

// Settings show setup progress and manual retries for the actual local feature,
// not the old synthetic worker controls or separate audio test workbench.
func (a *app) adaptiveSettingsRows(c *ui.Context, row func(string, string, func())) {
	q, m := &a.localFiles, &a.modelPacks
	row(l10n.T("Adaptive Transition"), l10n.T("Prepare beat-aligned or smooth fallback transitions between your local tracks."), func() {
		enabled := !a.settings.LocalAdaptiveTransitionOff
		if ui.Switch(c.Key("adaptive-transition-setting"), &enabled).Label(l10n.T("Adaptive Transition")).Disabled(q.mixing).Changed() {
			a.setLocalAdaptiveTransition(enabled)
			a.redraw()
		}
	})
	if m.mixReady && (m.operation == "" || m.operation != "status" && m.pack != "automix") {
		return
	}
	busy := m.operation != "" || a.localModel.processing || q.planning || q.mixWorkerRunning || q.karaoke.busy()
	owned := m.operation == "status" || m.pack == "automix" && m.operation == "install"
	description := "Check whether the optional local model is installed."
	switch {
	case owned && m.cancelling:
		description = "Cancelling model operation…"
	case owned && m.operation == "status":
		description = "Checking downloaded files…"
	case owned && m.operation == "install":
		description = "Downloading and verifying…"
	case m.notice != "":
		description = "Could not verify the models. Check installation status before retrying."
	case m.known && !m.mixReady:
		description = "32.2 MB model download; first pack also downloads a shared 13.5 MB runtime."
	}
	row(l10n.T(adaptiveReadinessTitle), l10n.T(description), func() {
		switch {
		case owned:
			if motionButton(c.Key("adaptive-cancel"), l10n.T("Cancel")).Disabled(m.cancelling).Clicked() {
				a.cancelModelOperation()
			}
		case m.known && !m.mixReady:
			if motionButton(c.Key("adaptive-install"), l10n.T("Download model pack")).Label(l10n.T("Download Adaptive Transition models")).Tooltip(l10n.T("Download Adaptive Transition models")).Disabled(busy).Clicked() {
				a.modelCommand("install", "automix")
			}
		default:
			if motionButton(c.Key("adaptive-check"), l10n.T("Check model status")).Disabled(busy).Clicked() {
				a.modelCommand("status", "")
			}
		}
	})
}

type adaptiveStatus struct {
	short, detail string
	working       bool
}

// Use actual queue and renderer state. Enabled is not equivalent to preparing,
// and a ready model alone is not equivalent to a prepared playable transition.
func (a *app) localAdaptiveStatus() (adaptiveStatus, bool) {
	if !crossfadeHere || !a.localPresentationActive() {
		return adaptiveStatus{}, false
	}
	q, m := &a.localFiles, &a.modelPacks
	if _, ok := q.selected(); !ok {
		return adaptiveStatus{}, false
	}
	makeStatus := func(label, detail string, working bool) (adaptiveStatus, bool) {
		return adaptiveStatus{label, detail, working}, true
	}
	switch {
	case q.mixing:
		if !q.playing {
			return makeStatus("Paused", "Adaptive Transition paused.", false)
		}
		detail := q.mixStatus
		if detail == "" {
			detail = "Playing model-powered DJ transition."
		}
		return makeStatus("Mixing", detail, true)
	case !q.mixEnabled:
		return makeStatus("Off", "Adaptive Transition is off.", false)
	case q.karaoke.busy() || q.karaoke.enabled || q.karaoke.asset != 0:
		return makeStatus("Karaoke", "Adaptive Transition paused while Karaoke is active.", false)
	case q.repeat == player.RepeatOne:
		return makeStatus("Original playback", "Keeping the original transition for this track.", false)
	case q.current+1 >= q.limit() && len(q.streamingTail) > 0:
		return makeStatus("Streaming next", "The next song uses streaming playback.", false)
	case q.current+1 >= q.limit():
		return makeStatus("No next track", "Waiting for the next local track.", false)
	case a.localKeepsAlbumTransition():
		return makeStatus("Original playback", "Keeping the original transition for this track.", false)
	case q.planning:
		return makeStatus("Preparing", "Analyzing next local transition…", true)
	case q.clipID != 0 && !q.mixPrepared:
		return makeStatus("Preparing", "Preparing next local transition…", true)
	case q.clipID != 0 && q.mixPrepared:
		detail := q.mixStatus
		if detail == "" {
			detail = "DJ transition ready for the next track."
		}
		return makeStatus("Ready", detail, false)
	case !q.playing:
		return makeStatus("Paused", "Adaptive Transition paused.", false)
	case m.operation == "status":
		return makeStatus("Checking", "Checking Adaptive Transition models…", true)
	case m.operation == "install" && m.pack == "automix":
		return makeStatus("Downloading", "Downloading and verifying…", true)
	case !m.mixReady:
		return makeStatus("Original playback", "Adaptive Transition model not ready; original tracks will play.", false)
	}
	switch q.mixStatus {
	case "No reliable shared beat grid; keeping original tracks.", "Transition was not ready; keeping original playback.", "Model transition unavailable; keeping original playback.", "Keeping the original transition for this track.":
		return makeStatus("Original playback", q.mixStatus, false)
	}
	return makeStatus("Waiting", "Waiting for transition preparation.", false)
}

// A static status readout, not another toggle or animation. The full reason is
// available to assistive technology and in the tooltip even when the dock is
// narrow. Only local presentation mounts it; streaming playback is untouched.
func (a *app) playbackAdaptiveStatus() (adaptiveStatus, bool) {
	if a.localPresentationActive() {
		return a.localAdaptiveStatus()
	}
	if a.pl != nil {
		if status := a.pl.PlaylistTransitionStatus(); status != "" {
			return adaptiveStatus{short: status, detail: status, working: status == "Preparing"}, true
		}
	}
	return adaptiveStatus{}, false
}

func (a *app) localAdaptiveStatusView(c *ui.Context, muted, accent ui.Color, dock bool) {
	status, ok := a.playbackAdaptiveStatus()
	if !ok || dock && a.nowPlaying {
		return
	}
	if !a.localPresentationActive() {
		c.After(250 * time.Millisecond)
	}
	title := l10n.T("Adaptive Transition") + " · " + l10n.T(status.short)
	detail := l10n.T("Adaptive Transition") + " · " + l10n.T(status.detail)
	ink := muted
	if status.working || status.short == "Ready" {
		ink = accent
	}
	row := ui.Row(c).MinWidth(0).Gap(4).AlignItems(ui.Center).Role(ui.RoleStatus).Label(title).Tooltip(detail)
	if dock {
		row.Shrink(1)
	} else {
		row.Shrink(1).MaxWidth(126).Height(28)
	}
	row.Children(func() {
		identityIconAt(c, iconShuffle, 13).TextColor(ink).Shrink(0)
		text := l10n.T(status.short)
		if dock {
			text = l10n.T("Adaptive") + " · " + text
		}
		ui.Text(c, text).SingleLine().MinWidth(0).Shrink(1).FontSize(10.5).FontWeight(550).TextColor(ink)
	})
}
