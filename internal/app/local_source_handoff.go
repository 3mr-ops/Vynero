package app

import (
	"time"

	"vinyl/internal/l10n"
)

type localSourceHandoff struct {
	probe    func() (quiet, superseded bool)
	start    func()
	timer    *time.Timer
	deadline time.Time
}

const (
	localSwitching     = "Switching to local audio…"
	localPauseFailed   = "Streaming did not confirm the pause. Local audio hasn’t started. Try Play again."
	localOnOtherDevice = "Streaming is active on another device. Pause it there, then play your local song."
)

func (q *localQueue) cancelHandoff() {
	if h := q.handoff; h != nil && h.timer != nil {
		h.timer.Stop()
	}
	q.handoff = nil
	if q.notice == localSwitching {
		q.notice = ""
	}
}
func (a *app) localHandoffNotice(s string) {
	a.localFiles.notice = s
	a.toast = l10n.T(s)
}

// Called only for an explicit local play request, never just by opening the
// library or by receiving a delayed 'ended' from a former local session.
func (a *app) afterProviderPause(start func()) {
	q := &a.localFiles
	if a.isRemote() && (!a.pl.IsRemote() || a.providerPlaying()) {
		q.cancelHandoff()
		a.localHandoffNotice(localOnOtherDevice)
		return
	}
	if h := q.handoff; h != nil {
		if _, stale := h.probe(); !stale {
			h.start = start // Latest deliberate selection wins; only one pause in flight.
			return
		}
		q.cancelHandoff()
	}
	if q.active && !a.providerPlaying() && !a.pl.Loading() {
		start()
		return
	}
	h := &localSourceHandoff{start: start, probe: a.pl.PauseForLocalFiles(), deadline: time.Now().Add(2500 * time.Millisecond)}
	q.handoff = h
	a.checkLocalHandoff(h, time.Now())
}
func (a *app) checkLocalHandoff(h *localSourceHandoff, now time.Time) {
	q := &a.localFiles
	if q.handoff != h {
		return
	}
	quiet, superseded := h.probe()
	switch {
	case a.isRemote() && (!a.pl.IsRemote() || a.providerPlaying()):
		q.cancelHandoff()
		a.localHandoffNotice(localOnOtherDevice)
	case a.quitting || superseded:
		q.cancelHandoff()
	case quiet:
		q.cancelHandoff()
		h.start()
	case !now.Before(h.deadline):
		q.cancelHandoff()
		a.localHandoffNotice(localPauseFailed)
	default:
		q.notice = localSwitching
		post := q.post
		if post == nil {
			post = a.post
		}
		h.timer = time.AfterFunc(32*time.Millisecond, func() { post(func() { a.checkLocalHandoff(h, time.Now()) }) })
	}
}
