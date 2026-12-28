package player

import (
	"fmt"
	"math"
)

// AutoMixMode is an opt-in ending. The empty value preserves existing playback.
type AutoMixMode string

const (
	MixOff       AutoMixMode = ""
	MixAutomatic AutoMixMode = "automatic"
	MixReverb    AutoMixMode = "reverb"
	MixHit       AutoMixMode = "hit"
	MixTape      AutoMixMode = "tape"
	MixEcho      AutoMixMode = "echo"
	MixFilter    AutoMixMode = "filter"
)

func (m AutoMixMode) Valid() AutoMixMode {
	switch m {
	case MixAutomatic, MixReverb, MixHit, MixTape, MixEcho, MixFilter:
		return m
	}
	return MixOff
}
func (p *Player) SetAutoMix(m AutoMixMode) {
	p.autoMix = m.Valid()
	p.syncAutoMix()
}

// SetAutoMixLead independently sets when an ending starts in seconds before
// the song's end. An older profile (zero/missing) gets the three-second default.
func NormalizeAutoMixLead(seconds float64) float64 {
	if math.IsNaN(seconds) || math.IsInf(seconds, 0) || seconds <= 0 {
		return 3
	}
	return min(12, max(1, seconds))
}
func (p *Player) SetAutoMixLead(seconds float64) {
	p.mixLead = NormalizeAutoMixLead(seconds)
	p.syncAutoMix()
}

// Ending choices do not create an alternate media resolver or access another
// device. Protect album joins and same-track loops, regardless of type of queue.
func (p *Player) mixPlan() AutoMixMode {
	m := p.autoMix
	if m == MixOff || p.track == nil || p.repeat == RepeatOne || p.showsVideo || p.IsRemote() || p.at < 0 || p.at >= len(p.order) {
		return MixOff
	}
	at := p.at + 1
	if at == len(p.order) && p.repeat == RepeatAll {
		at = 0
	}
	if at < len(p.order) {
		next := p.queue[p.order[at]]
		if p.track.ID == next.ID || p.track.Album.ID != "" && p.track.Album.ID == next.Album.ID {
			return MixOff
		}
	}
	return m
}
func (p *Player) syncAutoMix() {
	out, ok := p.out.(*webOut)
	if !ok || out.w == nil || out.video {
		p.mixOutput = nil
		p.mixSent = MixOff
		return
	}
	mode := p.mixPlan()
	lead := NormalizeAutoMixLead(p.mixLead)
	if out == p.mixOutput && mode == p.mixSent && lead == p.mixSentLead {
		return
	}
	prior := p.mixSent
	p.mixOutput, p.mixSent, p.mixSentLead = out, mode, lead
	if mode != MixOff || prior != MixOff {
		out.w.send(fmt.Sprintf("vinyl.mix(%d,%q,%g)", out.gen, mode, lead))
	}
}
func (p *Player) PreviewAutoMix() bool {
	if p.playing || p.IsRemote() || p.autoMix == MixOff {
		return false
	}
	if p.Web == nil && p.NewWeb != nil {
		web, err := p.NewWeb()
		if err != nil {
			return false
		}
		p.Web = web
	}
	if p.Web == nil {
		return false
	}
	p.updateIdle() // release an otherwise unused preview renderer after the normal idle timeout
	p.Web.send(fmt.Sprintf("vinyl.mixPreview(%q,%g,%g)", p.autoMix, min(1, max(0, p.volume)), NormalizeAutoMixLead(p.mixLead)))
	return true
}

// AutoMixRoute describes the currently active output; an absent route is not
// evidence that an effect works on a provider. The remote has no local graph.
func (p *Player) AutoMixRoute() string {
	if p.IsRemote() {
		return "remote"
	}
	if p.autoMix == MixOff || p.track == nil {
		return ""
	}
	if p.mixPlan() == MixOff {
		return "original"
	}
	o, ok := p.out.(*webOut)
	if !ok {
		return ""
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.mixRoute
}

// StopAutoMixPreview stops the optional audition when a different local
// audition starts; it does not pause or change the music.
func (p *Player) StopAutoMixPreview() {
	if p.Web != nil {
		p.Web.send("vinyl.stopMixPreview()")
	}
}
