package player

import (
	"crypto/rand"
	"fmt"
)

// PauseForLocalFiles is a pause-only request to this computer. Do not target
// a remote device or replace the provider queue. The returned probe is called
// on the UI thread, not from either renderer’s event handler.
func (p *Player) PauseForLocalFiles() func() (quiet, superseded bool) {
	if p.IsRemote() {
		return func() (bool, bool) { return !p.Playing() && !p.OutputPlaying(), !p.IsRemote() || p.Playing() }
	}
	if p.playing || p.OutputPlaying() || p.loading || p.awaiting || p.waiting || p.seeking {
		p.pauseOwnedOutput()
	}
	g, epoch, out := p.gen, p.localPlaybackEpoch, p.out
	type barrier struct {
		page   *Web
		ticket string
	}
	var barriers []barrier
	for _, page := range []*Web{p.Web, p.Video} {
		if page == nil || (len(barriers) != 0 && barriers[0].page == page) {
			continue
		}
		ticket := rand.Text()
		page.mu.Lock()
		page.localPauseTicket, page.localPauseDone = ticket, false
		page.mu.Unlock()
		page.send(fmt.Sprintf("vinyl.yieldToLocal(%q)", ticket))
		barriers = append(barriers, barrier{page, ticket})
	}
	return func() (bool, bool) {
		if p.gen != g || p.localPlaybackEpoch != epoch || p.out != out || p.playing || p.IsRemote() {
			return false, true
		}
		if p.OutputPlaying() {
			return false, false
		}
		for _, b := range barriers {
			b.page.mu.Lock()
			same, done := b.page.localPauseTicket == b.ticket, b.page.localPauseDone
			b.page.mu.Unlock()
			if !same {
				return false, true
			}
			if !done {
				return false, false
			}
		}
		return true, false
	}
}
