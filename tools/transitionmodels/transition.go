//go:build (windows || linux) && amd64

package main

import (
	"errors"
	"fmt"
	"math"
)

type cue struct {
	outSec, inSec, length, speed, score float64
	mode                                string
}

func vocalAt(x []float64, sec float64) float64 {
	if len(x) == 0 {
		return .5
	}
	i := max(0, min(len(x)-1, int(math.Round(sec*rate/1024))))
	return x[i]
}

// Seek an actual beat near each boundary; tell the caller when evidence is too weak.
// On close tempos use modest varispeed (DJ pitch follows speed, no key lock).
func chooseCue(a, b analysis, outDur, inDur float64) (cue, error) {
	if outDur < 2 || inDur < 2 {
		return cue{}, errors.New("both preview sections must be at least two seconds")
	}
	fallback := func() cue {
		d := min(2., outDur*.4, inDur*.4)
		return cue{outDur - d, 0, d, 1, 0, "equal-power fallback (no reliable shared grid)"}
	}
	if a.bpm < 40 || b.bpm < 40 || len(a.beats) < 4 || len(b.beats) < 4 {
		return fallback(), nil
	}
	speed := a.bpm / b.bpm
	if speed < .94 || speed > 1.06 {
		return fallback(), nil
	}
	length := 4 * 60 / a.bpm
	if length > outDur*.7 || length*speed > inDur*.7 {
		return fallback(), nil
	}
	isDown := func(t float64, d []float64) bool {
		for _, v := range d {
			if math.Abs(t-v) < .075 {
				return true
			}
		}
		return false
	}
	c := cue{score: math.Inf(1)}
	target := outDur - length
	for _, o := range a.beats {
		if o < max(0., target-7.) || o+length > outDur {
			continue
		}
		for _, i := range b.beats {
			if i > 6 || i+length*speed > inDur {
				continue
			}
			sum := 0.
			for k := 0; k < 32; k++ {
				s := (float64(k) + .5) / 32 * length
				sum += vocalAt(a.voice, o+s) * vocalAt(b.voice, i+s*speed)
			}
			collision := sum / 32
			score := collision + .014*(target-o) + .016*i
			if isDown(o, a.down) && isDown(i, b.down) {
				score -= .15
			}
			if score < c.score {
				c = cue{o, i, length, speed, score, "beat-aligned, vocal-aware"}
			}
		}
	}
	if math.IsInf(c.score, 1) {
		return fallback(), nil
	}
	return c, nil
}
func linear(x []float32, idx float64) float64 {
	if idx < 0 || idx >= float64(len(x)) {
		return 0
	}
	i := int(idx)
	if i >= len(x)-1 {
		return float64(x[i])
	}
	f := idx - float64(i)
	return float64(x[i])*(1-f) + float64(x[i+1])*f
}
func renderTransition(a, b pcm, c cue) pcm {
	lead := min(3., c.outSec)
	tail := min(3., (float64(len(b.l))/rate-c.inSec)/c.speed-c.length)
	n := int(math.Floor((lead + c.length + max(tail, 0)) * rate))
	r := pcm{make([]float32, n), make([]float32, n)}
	for k := range r.l {
		t := float64(k)/rate - lead
		u := max(0., min(1., t/c.length))
		g1, g2 := math.Cos(u*math.Pi/2), math.Sin(u*math.Pi/2)
		for j := 0; j < 2; j++ {
			p, q := a.l, b.l
			dst := r.l
			if j == 1 {
				p, q, dst = a.r, b.r, r.r
			}
			v := g1*linear(p, (c.outSec+t)*rate) + g2*linear(q, (c.inSec+t*c.speed)*rate)
			dst[k] = float32(v)
		}
	}
	var peak float32
	for k := range r.l {
		peak = max(peak, float32(math.Abs(float64(r.l[k]))), float32(math.Abs(float64(r.r[k]))))
	}
	if peak > .98 {
		for k := range r.l {
			r.l[k] *= .98 / peak
			r.r[k] *= .98 / peak
		}
	}
	return r
}
func mixPreview(t *api, dir string, args []string) (map[string]any, string, error) {
	if len(args) != 3 {
		return nil, "", errors.New("select two local WAV, MP3 or FLAC tracks and a new preview WAV destination")
	}
	a, base, e := audioWindow(args[0], 20*rate, true)
	if e != nil {
		return nil, "", e
	}
	b, _, e := audioWindow(args[1], 20*rate, false)
	if e != nil {
		return nil, "", e
	}
	x, e := automix(t, dir, a)
	if e != nil {
		return nil, "", e
	}
	y, e := automix(t, dir, b)
	if e != nil {
		return nil, "", e
	}
	c, e := chooseCue(x, y, float64(len(a.l))/rate, float64(len(b.l))/rate)
	if e != nil {
		return nil, "", e
	}
	p := renderTransition(a, b, c)
	if e = writeNewWAV(args[2], p); e != nil {
		return nil, "", e
	}
	return map[string]any{"outgoingCueSeconds": base + c.outSec, "incomingCueSeconds": c.inSec, "overlapSeconds": c.length, "incomingSpeed": c.speed, "outgoingBpm": x.bpm, "incomingBpm": y.bpm, "secondsRendered": float64(len(p.l)) / rate, "mode": c.mode}, fmt.Sprintf("Saved a %.1f-second transition preview (%s), with %.1f s overlap. Original files unchanged.", float64(len(p.l))/rate, c.mode, c.length), nil
}
