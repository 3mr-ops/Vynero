package app

import (
	"slices"

	"vinyl/internal/l10n"
	"vinyl/internal/spotify"
)

// The streaming tail is metadata only. LocalDeck must never be given a
// provider URI, remote audio data, or model job for a streaming entry.
// At the end of the local queue the existing provider player takes over.
func (a *app) addStreamingToLocalQueue(track spotify.Track) {
	q := &a.localFiles
	if !a.localPresentationActive() || track.Local || track.ID == "" || !track.Playable() {
		return
	}
	if slices.ContainsFunc(q.streamingTail, func(v spotify.Track) bool { return v.ID == track.ID && v.Episode == track.Episode }) {
		a.toast = l10n.T("This song is already in the queue")
		return
	}
	if len(q.streamingTail) >= maxLocalSongs {
		a.toast = l10n.T("Local queue is full.")
		return
	}
	q.streamingTail = append(q.streamingTail, track)
	q.revision++
	a.toast = l10n.T("Added to queue")
}

func (a *app) clearLocalStreamingTail() {
	q := &a.localFiles
	q.streamingTail = nil
	q.streamingHandoffID = ""
	q.revision++
}

// At a deliberate jump or the natural boundary, stop the local renderer,
// then use the already supported provider queue operation. No automatic
// remote-device takeover and no attempt to run local audio effects on streams.
func (a *app) playLocalStreamingTail(index int) bool {
	q := &a.localFiles
	if index < 0 || index >= len(q.streamingTail) || !q.active || q.streamingHandoffID != "" {
		return false
	}
	if a.isRemote() {
		q.notice = "Streaming queue is waiting for playback on this device."
		a.toast = l10n.T(q.notice)
		return false
	}
	tracks := slices.Clone(q.streamingTail)
	q.streamingHandoffID = tracks[index].ID
	q.clearKaraoke()
	q.playing, q.mixing = false, false
	q.clearPlan()
	if q.transport != nil {
		q.transport.Send("stop", q.gen)
	}
	q.active = false
	q.notice = ""
	// Existing native playback is responsible for normal authorization,
	// availability and error handling. This is not a new streaming path.
	a.pl.PlayQueueInContext(tracks, index, "")
	return true
}

// Only discard the tail after the real player confirms the requested track
// is the active streaming item, not when a controller merely accepts a command.
// A failed start leaves the local queue recoverable.
func (a *app) acknowledgeLocalStreamingTail() {
	q := &a.localFiles
	if q.streamingHandoffID == "" || a.pl == nil || !a.providerPlaying() {
		return
	}
	if tr := a.pl.Current(); tr != nil && tr.ID == q.streamingHandoffID && !tr.Local {
		a.clearLocalStreamingTail()
	}
}
