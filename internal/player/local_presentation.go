package player

import (
	"time"
	"vinyl/internal/spotify"
)

// A local presentation is deliberately not a second provider session.
// It exposes the independently controlled local queue as the same read-only
// playback model the existing dock, art, queue and visualizers already use.
// It owns no Web, provider cache, resolver or lyric-network work.
type LocalPresentation struct {
	p           *Player
	out         presentationOutput
	revision    uint64
	initialized bool
}
type presentationOutput struct {
	position, duration time.Duration
	observed           time.Time
	playing            bool
}

func (o *presentationOutput) Play()                   {}
func (o *presentationOutput) Pause()                  {}
func (o *presentationOutput) Seek(time.Duration)      {}
func (o *presentationOutput) SetVolume(float64)       {}
func (o *presentationOutput) Close()                  {}
func (o *presentationOutput) OnEnd(func()) func()     { return func() {} }
func (o *presentationOutput) Playing() bool           { return o.playing }
func (o *presentationOutput) Duration() time.Duration { return o.duration }
func (o *presentationOutput) Position() time.Duration {
	pos := o.position
	if o.playing && !o.observed.IsZero() {
		pos += max(0, time.Since(o.observed))
	}
	if o.duration > 0 {
		pos = min(pos, o.duration)
	}
	return max(0, pos)
}
func NewLocalPresentation(control func(string, any) bool) *LocalPresentation {
	l := &LocalPresentation{}
	// Do not call New: it would claim global media-session handlers.
	l.p = &Player{at: -1, volume: .8, lyricsLoaded: true, localPresentation: true, Control: func(action string, value any) bool {
		if control != nil {
			control(action, value)
		}
		return true
	}}
	l.p.out = &l.out
	return l
}
func (l *LocalPresentation) Player() *Player { return l.p }
func (l *LocalPresentation) Update(tracks []spotify.Track, revision uint64, at int, pos, duration time.Duration, observed time.Time, playing, shuffle bool, repeat RepeatMode, volume float64) {
	p := l.p
	if !l.initialized || l.revision != revision {
		l.initialized, l.revision = true, revision
		p.queue = append([]spotify.Track(nil), tracks...)
		p.order = make([]int, len(tracks))
		for i := range p.order {
			p.order[i] = i
		}
		p.queueOrderVersion++
	}
	p.at = at
	p.track = nil
	if at >= 0 && at < len(p.queue) {
		p.queue[at].Duration = duration.Milliseconds()
		p.track = &p.queue[at]
	}
	l.out.position, l.out.duration, l.out.observed, l.out.playing = pos, duration, observed, playing
	p.playing, p.loading, p.shuffle, p.repeat, p.volume = playing, duration <= 0, shuffle, repeat, volume
	if p.track == nil {
		p.loading = false
		p.playing = false
	}
}
