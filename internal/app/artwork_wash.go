package app

import (
	"time"

	"github.com/egoist/mygo/ui"
	"vinyl/internal/spotify"
)

const (
	washFade         = 560 * time.Millisecond
	washMissingGrace = 3 * time.Second
	washLoadGrace    = 30 * time.Second
)

type washTrackKey struct {
	id, uid        string
	local, episode bool
}

func washKey(tr *spotify.Track) washTrackKey {
	if tr == nil {
		return washTrackKey{}
	}
	return washTrackKey{tr.ID, tr.UID, tr.Local, tr.Episode}
}

// The visualizer stays selected before a bitmap arrives. Hold at most the two
// last displayed, same-profile pictures; do not make a new raster or copy an
// album image each frame. The active renderer still owns its single original.
type artworkWashState struct {
	active            bool
	accountGen        int
	global            string
	shown, before     *artwork
	source            string
	track             washTrackKey
	request           washTrackKey
	requestSource     string
	pendingAt, fadeAt time.Time
}

// A Connect update can temporarily lack its album ID while retaining a
// provider picture. Until that exact album is known, choosing the raw URL
// risks flashing the uncustomized cover rather than the local override.
func (a *app) washArtworkResolved(tr *spotify.Track) bool {
	if tr == nil {
		return false
	}
	if tr.Local {
		if i := localIndex(&a.localFiles, tr.ID); i >= 0 {
			return a.localFiles.songs[i].meta.Key != ""
		}
		return tr.Album.PicURL != ""
	}
	if tr.Episode || len(a.settings.appearances) == 0 || tr.Album.ID != "" {
		return true
	}
	if a.connect != nil {
		if known, ok := a.connect.known[tr.URI()]; ok {
			return known.Album.ID != ""
		}
	}
	return false
}

func washCustomSource(s string) bool { return localAppearanceSource(s) || localMediaArtSource(s) }

func (s *artworkWashState) finish(now time.Time) {
	if s.before != nil && (s.fadeAt.IsZero() || now.Sub(s.fadeAt) >= washFade) {
		s.before, s.fadeAt = nil, time.Time{}
	}
}

func washBlend(t float32) (out, in float32) {
	t = clamp01(t)
	// Incoming artwork gains opacity quickly, outgoing decays more slowly.
	// Their combined coverage remains near opaque, not a dip to black.
	u := 1 - t
	return 1 - t*t*t, 1 - u*u*u
}

func (s *artworkWashState) present(c *ui.Context, tr *spotify.Track, source string, resolved bool, next *artwork, gen int, global string) *artwork {
	key := washKey(tr)
	now := c.Now()
	if !s.active || s.accountGen != gen || (s.track != (washTrackKey{}) && s.track.local != key.local) {
		*s = artworkWashState{active: true, accountGen: gen, global: global}
	}
	s.global = global
	s.finish(now)
	instant := c.Preferences().ReduceMotion || c.WindowHidden()
	if instant {
		s.before, s.fadeAt = nil, time.Time{}
	}
	// Real same-track edit/reset must never show an invalidated local
	// override; preserving a previous *different track* is a transition.
	if resolved && s.shown != nil && key == s.track && source != s.source &&
		(washCustomSource(source) || washCustomSource(s.source)) {
		s.shown, s.before, s.source, s.fadeAt = nil, nil, "", time.Time{}
	}
	if !resolved || bitmap(next) == nil || next.failed {
		if s.pendingAt.IsZero() || s.request != key || s.requestSource != source {
			s.request, s.requestSource, s.pendingAt = key, source, now
		}
		// If there is truly no incoming cover, eventually show only the
		// normal gradient in the Wash layout. Do not retain it forever.
		if s.shown != nil {
			hold := washLoadGrace
			if resolved && source == "" {
				hold = washMissingGrace
			}
			if wait := hold - now.Sub(s.pendingAt); wait > 0 {
				c.After(wait)
			} else {
				s.shown, s.before, s.source, s.fadeAt = nil, nil, "", time.Time{}
			}
		}
		return s.shown
	}
	s.pendingAt = time.Time{}
	s.request, s.requestSource = key, source
	if s.source == source {
		// A genuine master replaces the same-image bounded rendition
		// without restarting a transition (even if it arrived mid-fade).
		s.shown, s.track = next, key
		return next
	}
	if s.shown != nil && !instant {
		old := s.shown
		// A rapid skip during a transition keeps the dominant visible
		// picture instead of accumulating an unbounded stack of covers.
		if s.before != nil {
			progress := clamp01(float32(now.Sub(s.fadeAt)) / float32(washFade))
			_, incoming := washBlend(progress)
			if incoming < .5 {
				old = s.before
			}
		}
		s.before, s.fadeAt = old, now
	} else {
		s.before, s.fadeAt = nil, time.Time{}
	}
	s.shown, s.source, s.track = next, source, key
	return next
}

func paintArtworkWashImage(p *ui.Painter, bmp *ui.Bitmap, r ui.Rect, alpha float32) {
	if bmp == nil || alpha <= 0 || r.W <= 0 || r.H <= 0 {
		return
	}
	w, h := bmp.Size()
	if w <= 0 || h <= 0 {
		return
	}
	p.ImageRegion(bmp, ui.Rect{}, coverRect(r, float32(w), float32(h)), ui.ImageOptions{Tint: white.Alpha(alpha)})
}

// Paint only the short crossfade; after it settles there is no animation
// request and no outgoing original reference. The mask and controls stay put.
func (s *artworkWashState) paint(p *ui.Painter, r ui.Rect) {
	s.finish(p.Now())
	p.Clip(r, 0, func() {
		if s.before == nil {
			paintArtworkWashImage(p, bitmap(s.shown), r, 1)
			return
		}
		out, in := washBlend(float32(p.Now().Sub(s.fadeAt)) / float32(washFade))
		paintArtworkWashImage(p, bitmap(s.before), r, out)
		paintArtworkWashImage(p, bitmap(s.shown), r, in)
		p.AnimationFrameRate(activePaintFPS)
	})
}
