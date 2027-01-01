package app

import (
	"context"
	"vinyl/internal/spotify"
)

// The active flyout owns incomplete metadata, never the main playlist cache.
// This type also exists on non-Windows builds because app state is shared.
type taskbarPlaylistProgress struct {
	stop    context.CancelFunc
	partial *spotify.Playlist
	pending *taskbarPendingPlayback
}

type taskbarPendingPlayback struct {
	at      int
	shuffle bool
	id, uid string
}

func (p *taskbarPlaylistProgress) cancel() {
	if p.stop != nil {
		p.stop()
		p.stop = nil
	}
	p.pending = nil
}

func (p *taskbarPlaylistProgress) queue(at int, shuffle bool) {
	req := &taskbarPendingPlayback{at: at, shuffle: shuffle}
	if at >= 0 {
		if p.partial == nil || at >= len(p.partial.Tracks) || !p.partial.Tracks[at].Playable() {
			return
		}
		tr := p.partial.Tracks[at]
		req.id, req.uid = tr.ID, tr.UID
	}
	p.pending = req
}

func (p *taskbarPendingPlayback) resolve(pl *spotify.Playlist) (int, bool) {
	if p.at < 0 {
		return p.at, true
	}
	same := func(t spotify.Track) bool { return t.ID == p.id && (p.uid == "" || t.UID == p.uid) }
	if p.at < len(pl.Tracks) && same(pl.Tracks[p.at]) {
		return p.at, true
	}
	for i, t := range pl.Tracks {
		if same(t) {
			return i, true
		}
	}
	return -1, false
}
