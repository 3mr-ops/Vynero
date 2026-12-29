//go:build (windows || linux) && amd64

package engine

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
)

const minCueConfidence = .55
const cueLimit = .10 // varispeed, not a time-stretch. ±10%, only while mixing.
const (
	modeBlend          = "beat-blend"
	modePhraseBlend    = "phrase-blend"
	modeSmoothFallback = "smooth-fallback"
)

type cue struct {
	outSec, inSec, length, speed, score float64
	mode                                string
	confidence                          float64
	pulse, bassSwap, vocalSwap, release float64
	octave                              float64
}

func (c cue) label() string {
	switch c.mode {
	case modeBlend:
		return "Beat-aligned DJ blend (bass exchange)"
	case modePhraseBlend:
		return "Phrase-aware filtered blend (original tempo)"
	default:
		return "Smooth fallback blend (original tempo)"
	}
}
func (c cue) transitionSeconds() float64 { return c.length + c.release }
func (c cue) incomingOffset(t float64) float64 {
	if t <= 0 {
		return t
	}
	if t <= c.length {
		return c.speed * t
	}
	extra := t - c.length
	if c.release <= 0 {
		return c.speed*c.length + extra
	}
	if extra >= c.release {
		return c.speed*c.length + c.release*(1+c.speed)/2 + extra - c.release
	}
	u := extra / c.release
	// Integral of a cubic smoothstep speed ramp. At the end, speed is exactly 1,
	// so playing the original incoming file from the reported offset is continuous.
	return c.speed*c.length + c.speed*extra + (1-c.speed)*c.release*(u*u*u-.5*u*u*u*u)
}
func quantSec(t float64) float64      { return math.Round(t*rate) / rate }
func clamp(v, lo, hi float64) float64 { return max(lo, min(v, hi)) }
func smooth(lo, hi, t float64) float64 {
	if hi <= lo {
		if t < lo {
			return 0
		}
		return 1
	}
	v := clamp((t-lo)/(hi-lo), 0, 1)
	return v * v * (3 - 2*v)
}
func vocalAt(x []float64, sec float64) float64 {
	if len(x) == 0 {
		return .5
	}
	f := clamp(sec*rate/1024, 0, float64(len(x)-1))
	j := int(f)
	if j == len(x)-1 {
		return x[j]
	}
	return x[j] + (x[j+1]-x[j])*(f-float64(j))
}
func voiceAt(a analysis, s float64) float64 {
	v := clamp(vocalAt(a.voice, s), 0, 1)
	// The network predicts a spectral voice fraction. Near silence, a ratio
	// alone is meaningless, and must not suppress otherwise useful phrase cues.
	if len(a.loud) > 0 {
		v *= smooth(.008, .045, vocalAt(a.loud, s))
	}
	return v
}

type beatGrid struct{ period, confidence, meter float64 }

func grid(a analysis) beatGrid {
	if a.bpm < 40 || a.bpm > 240 || len(a.beats) < 5 {
		return beatGrid{}
	}
	p := 60 / a.bpm
	var score, one float64
	count := 0
	for j := 1; j < len(a.beats); j++ {
		gap := a.beats[j] - a.beats[j-1]
		q := gap / p
		k := math.Round(q)
		count++
		if k < 1 || k > 4 {
			continue
		}
		err := math.Abs(q - k)
		if err > .20 {
			continue
		}
		w := 1 - err/.25
		if k > 1 {
			w *= .7 / k
		}
		score += w
		if k == 1 {
			one++
		}
	}
	if count == 0 {
		return beatGrid{}
	}
	// Require sustained consecutive evidence, not a lucky pair of events.
	confidence := score / float64(count) * (.75 + .25*min(1, one/6))
	if a.strength > 0 {
		confidence *= .85 + .15*clamp(a.strength, 0, 1)
	}
	confidence = clamp(confidence, 0, 1)
	goodDown := 0
	meterGaps := 0
	for j := 1; j < len(a.down); j++ {
		q := (a.down[j] - a.down[j-1]) / p
		k := math.Round(q)
		if near(a.beats, a.down[j], .09) && near(a.beats, a.down[j-1], .09) {
			meterGaps++
			if (k == 3 || k == 4 || k == 6 || k == 8) && math.Abs(q-k) < .22 {
				goodDown++
			}
		}
	}
	meter := 0.
	if meterGaps >= 1 {
		meter = float64(goodDown) / float64(meterGaps)
	}
	return beatGrid{p, confidence, meter}
}
func near(events []float64, t, tol float64) bool {
	pos := sort.SearchFloat64s(events, t)
	return pos < len(events) && math.Abs(events[pos]-t) <= tol || pos > 0 && math.Abs(events[pos-1]-t) <= tol
}
func lock(events []float64, start, interval, duration, speed float64) float64 {
	if interval <= 0 {
		return 0
	}
	var hits, total float64
	eps := min(.075, .16*interval*speed)
	for x := 0.; x < duration-interval*.16; x += interval {
		total++
		if near(events, start+x*speed, eps) {
			hits++
		}
	}
	if total < 3 {
		return 0
	}
	return hits / total
}
func tempoRatio(a, b analysis) (speed, octave float64) {
	best := math.Inf(1)
	for _, f := range []float64{1, 2, .5} {
		s := a.bpm / (b.bpm * f)
		if s <= 0 {
			continue
		}
		d := math.Abs(math.Log(s))
		if d < best {
			best = d
			speed = s
			octave = f
		}
	}
	return
}

// A weak/shared-grid mismatch should not turn Adaptive Transition into a
// cut. Preserve each track's actual tempo and use a short filtered blend.
// Reliable individual grids let us prefer phrase/downbeat entrances,
// without pretending their pulses are synchronized with each other.
func endingCue(a, b analysis, ga, gb beatGrid, outDur, inDur float64) cue {
	conf := min(ga.confidence, gb.confidence)
	reliable := conf >= minCueConfidence
	mode := modeSmoothFallback
	length := min(2.0, .65*min(outDur, inDur))
	if reliable {
		mode = modePhraseBlend
		length = min(clamp(3*ga.period, 1.5, 2.4), .65*min(outDur, inDur))
	}
	length = quantSec(length)
	// Preserve the full outgoing ending and incoming intro by default.
	base := cue{outSec: quantSec(max(0, outDur-length)), inSec: 0, length: length,
		speed: 1, mode: mode, confidence: conf, octave: 1}
	if !reliable {
		return base
	}
	// Search a small area around each natural boundary: no large source
	// skips or forced rate change. The incoming downbeat may be at the
	// opening or arrive in the center of the unwarped handoff.
	outStarts, inStarts := []float64{base.outSec}, []float64{0}
	for _, event := range a.beats {
		o := quantSec(event - .55*length)
		if o >= max(0, base.outSec-.55) && o <= base.outSec {
			outStarts = append(outStarts, o)
		}
	}
	for _, event := range b.beats {
		i := quantSec(event - .48*length)
		if i >= 0 && i <= .72 && i+length <= inDur-.03 {
			inStarts = append(inStarts, i)
		}
	}
	best := math.Inf(1)
	naturalOut := base.outSec
	for _, o := range outStarts {
		for _, i := range inStarts {
			// Prefer a vocal-clear handoff, independently resolved pulse
			// points and small introduction/tail losses.
			collision := 0.
			for k := 0; k < 24; k++ {
				u := (float64(k) + .5) / 24
				collision += math.Sin(math.Pi*u) * voiceAt(a, o+u*length) * voiceAt(b, i+u*length)
			}
			score := 1.1*collision/24 + .38*(naturalOut-o) + .43*i
			if near(a.beats, o+.55*length, .075) {
				score -= .15
			}
			if near(a.down, o+.55*length, .075) {
				score -= .23 * ga.meter
			}
			if near(b.beats, i, .075) || near(b.beats, i+.48*length, .075) {
				score -= .14
			}
			if near(b.down, i, .075) || near(b.down, i+.48*length, .075) {
				score -= .23 * gb.meter
			}
			if score < best {
				best = score
				base.outSec, base.inSec = o, i
			}
		}
	}
	return base
}

// Pair model-estimated beat events, not just BPM numbers, and search complete
// musical phrases near the ending and introduction. Half/double BPM is treated
// as octave ambiguity; the physical pulses must still coincide.
func chooseCue(a, b analysis, outDur, inDur float64) (cue, error) {
	if outDur < 2 || inDur < 2 {
		return cue{}, errors.New("both preview sections must be at least two seconds")
	}
	ga, gb := grid(a), grid(b)
	fall := endingCue(a, b, ga, gb, outDur, inDur)
	if ga.confidence < minCueConfidence || gb.confidence < minCueConfidence {
		return fall, nil
	}
	speed, octave := tempoRatio(a, b)
	if speed < 1-cueLimit || speed > 1+cueLimit {
		return fall, nil
	}
	if math.Abs(speed-1) < .0025 {
		speed = 1
	}
	pulse := max(ga.period, gb.period/speed)
	c := cue{score: math.Inf(1)}
	for _, bars := range []float64{8, 4} {
		length := quantSec(bars * pulse)
		if length > min(8.5, outDur*.75) || length < 1.35 {
			continue
		}
		release := 0.
		if speed != 1 {
			release = quantSec(clamp(pulse, .4, 1.3))
		}
		needB := length*speed + release*(1+speed)/2
		for _, o0 := range a.beats {
			o := quantSec(o0)
			unused := outDur - o - length
			if unused < -0.00001 || unused > min(3., max(1., pulse*2.5)) || o < .09 {
				continue
			}
			for _, i0 := range b.beats {
				i := quantSec(i0)
				if i > min(5., max(2., pulse*5)) || i < 0 || i+needB > inDur-.015 {
					continue
				}
				lockA := lock(a.beats, o, pulse, length, 1)
				lockB := lock(b.beats, i, pulse, length, speed)
				if min(lockA, lockB) < .72 {
					continue
				}
				confidence := .45*min(ga.confidence, gb.confidence) + .55*min(lockA, lockB)
				if confidence < minCueConfidence {
					continue
				}
				collision := 0.
				for k := 0; k < 32; k++ {
					s := (float64(k) + .5) / 32 * length
					collision += voiceAt(a, o+s) * voiceAt(b, i+s*speed)
				}
				collision /= 32
				// Avoid reintroducing another song's vocal while one is already prominent.
				// Prefer two full bars over one when both work, especially with valid downbeats.
				score := 1.15*collision + .095*unused + .085*i + .28*(1-confidence) + .09*math.Abs(speed-1)
				if bars == 8 {
					score -= .08
				}
				if near(a.down, o, .08) {
					score -= .14 * ga.meter
				}
				if near(b.down, i, .08) {
					score -= .14 * gb.meter
				}
				if score >= c.score {
					continue
				}
				swap := quantSec(length * .5)
				bestSwap := math.Inf(1)
				// Bass changes on a shared pulse or downbeat nearest the phrase center.
				for s := pulse; s < length-.5*pulse; s += pulse {
					if s < length*.3 || s > length*.7 {
						continue
					}
					cost := math.Abs(s-length*.5) / length
					if near(a.down, o+s, .075) {
						cost -= .09 * ga.meter
					}
					if near(b.down, i+s*speed, .075) {
						cost -= .09 * gb.meter
					}
					if cost < bestSwap {
						bestSwap = cost
						swap = quantSec(s)
					}
				}
				voiceSwap := swap
				bestVoice := math.Inf(1)
				for k := -2; k <= 2; k++ {
					s := clamp(swap+float64(k)*pulse*.25, length*.28, length*.72)
					v := voiceAt(a, o+s) + voiceAt(b, i+s*speed) + .18*math.Abs(s-swap)/pulse
					if v < bestVoice {
						bestVoice = v
						voiceSwap = s
					}
				}
				c = cue{outSec: o, inSec: i, length: length, speed: speed, score: score, mode: modeBlend, confidence: clamp(confidence, 0, 1), pulse: pulse, bassSwap: swap, vocalSwap: quantSec(voiceSwap), release: release, octave: octave}
			}
		}
	}
	if math.IsInf(c.score, 1) {
		return fall, nil
	}
	return c, nil
}

func linear(x []float32, idx float64) float64 {
	if idx < 0 || idx >= float64(len(x)) {
		return 0
	}
	j := int(idx)
	if j >= len(x)-1 {
		return float64(x[j])
	}
	f := idx - float64(j)
	return float64(x[j])*(1-f) + float64(x[j+1])*f
}

// Independent deck filters with complementary outputs: low+mid+air is exactly
// dry audio. Low frequencies trade places on one beat rather than two kicks
// and basslines fighting at full volume. The vocal estimate controls MIDRANGE
// emphasis only; it is not an isolated vocal stem.
type crossover struct{ bass1, bass2, airLP float64 }

var bassCoeff = 1 - math.Exp(-2*math.Pi*155/rate)
var airCoeff = 1 - math.Exp(-2*math.Pi*3800/rate)

func (f *crossover) bands(v float64) (float64, float64, float64) {
	f.bass1 += bassCoeff * (v - f.bass1)
	f.bass2 += bassCoeff * (f.bass1 - f.bass2)
	f.airLP += airCoeff * (v - f.airLP)
	return f.bass2, f.airLP - f.bass2, v - f.airLP
}
func warm(f *crossover, x []float32, idx float64) {
	for j := int(idx) - rate/6; j < int(idx); j++ {
		f.bands(linear(x, float64(j)))
	}
}

type deckMix struct{ lowA, lowB, midA, midB, airA, airB float64 }

func blendGains(c cue, a, b analysis, t float64) deckMix {
	if t <= 0 {
		return deckMix{lowA: 1, midA: 1, airA: 1}
	}
	if t >= c.length {
		return deckMix{lowB: 1, midB: 1, airB: 1}
	}
	if c.mode != modeBlend {
		u := t / c.length
		// Different tempo basslines must not compete. Filter the outgoing
		// low end first, bring incoming weight back only as the old deck fades.
		lowA := 1 - smooth(.15, .55, u)
		lowB := smooth(.38, .86, u)
		// Gentle equal-power handover, softened for colliding midrange.
		eq := smooth(.07, .93, u)
		aM, bM := math.Cos(eq*math.Pi/2), math.Sin(eq*math.Pi/2)
		collision := smooth(.16, .48, min(voiceAt(a, c.outSec+t), voiceAt(b, c.inSec+t)))
		aM *= 1 - .33*collision*smooth(.42, .85, eq)
		bM *= 1 - .33*collision*(1-smooth(.15, .58, eq))
		aH := 1 - smooth(.42, 1, u)
		bH := smooth(0, .64, u)
		if total := aM + bM; total > 1.18 {
			aM *= 1.18 / total
			bM *= 1.18 / total
		}
		if total := aH + bH; total > 1.25 {
			aH *= 1.25 / total
			bH *= 1.25 / total
		}
		return deckMix{lowA, lowB, aM, bM, aH, bH}
	}
	// Fast bass handover on a shared beat, without a gap or dual-bass boost.
	span := min(.16, c.pulse*.30)
	uBass := smooth(c.bassSwap-span/2, c.bassSwap+span/2, t)
	// Air enters early (a high-passed teaser), mids trade on the vocal-safe turn,
	// old percussion exits in a separate phase. This is intentionally not an
	// identical full-band gain fade on each deck.
	width := max(.26, min(c.length*.55, c.pulse*1.6))
	uMid := smooth(c.vocalSwap-width/2, c.vocalSwap+width/2, t)
	aM, bM := 1-uMid, uMid
	vA, vB := voiceAt(a, c.outSec+t), voiceAt(b, c.inSec+c.incomingOffset(t))
	collision := smooth(.16, .48, min(vA, vB))
	// While both tracks contain likely vocals, duck the quieter deck's presence.
	// It is already nearly silent on each endpoint, keeping handover continuous.
	aM *= 1 - .48*collision*smooth(.42, .85, uMid)
	bM *= 1 - .48*collision*(1-smooth(.15, .58, uMid))
	aH := 1 - smooth(c.length*.45, c.length, t)
	bH := smooth(0, c.length*.40, t)
	if d := aH + bH; d > 1.3 {
		aH *= 1.3 / d
		bH *= 1.3 / d
	}
	return deckMix{1 - uBass, uBass, aM, bM, aH, bH}
}

// Render the exact transition segment, followed by (only for audition) dry
// original audio surrounding it. Both deck starts and resume offsets refer to
// source timestamps, and are not relative to the 20-second analysis windows.
func renderMix(a, b pcm, aa, bb analysis, c cue, audition bool) (pcm, float64, float64) {
	lead, tail := 0., 0.
	transition := quantSec(c.transitionSeconds())
	if audition {
		lead = quantSec(min(3., c.outSec))
		tail = quantSec(min(3., max(0., float64(len(b.l))/rate-c.inSec-c.incomingOffset(transition))))
	}
	n := int(math.Round((lead + transition + tail) * rate))
	r := pcm{make([]float32, n), make([]float32, n)}
	var fa, fb [2]crossover
	for ch, x := range [][]float32{a.l, a.r} {
		warm(&fa[ch], x, c.outSec*rate)
	}
	for ch, x := range [][]float32{b.l, b.r} {
		warm(&fb[ch], x, c.inSec*rate)
	}
	for k := range r.l {
		t := float64(k)/rate - lead
		g := blendGains(c, aa, bb, t)
		v := [2]float64{}
		for ch := 0; ch < 2; ch++ {
			x, y := a.l, b.l
			if ch == 1 {
				x, y = a.r, b.r
			}
			switch {
			case t < 0:
				v[ch] = linear(x, (c.outSec+t)*rate)
			case t >= c.length:
				v[ch] = linear(y, (c.inSec+c.incomingOffset(t))*rate)
			default:
				av := linear(x, (c.outSec+t)*rate)
				bv := linear(y, (c.inSec+c.incomingOffset(t))*rate)
				al, am, ah := fa[ch].bands(av)
				bl, bm, bh := fb[ch].bands(bv)
				v[ch] = g.lowA*al + g.midA*am + g.airA*ah + g.lowB*bl + g.midB*bm + g.airB*bh
			}
		}
		r.l[k], r.r[k] = float32(v[0]), float32(v[1])
	}
	start := int(math.Round(lead * rate))
	end := start + int(math.Round(c.length*rate))
	limitBlend(r, start, end)
	return r, lead, tail
}

// Linked feed-forward limiter with a small lookahead and gradual release.
// Only the mixed overlap can be attenuated; never normalize the full clip.
// The two dry splice endpoints retain unity gain unless the source itself
// would be out of range (input files are already checked/clamped).
func limitBlend(r pcm, start, end int) {
	start = max(0, min(start, len(r.l)))
	end = max(start, min(end, len(r.l)))
	n := end - start
	envelope := make([]float64, n)
	need := 1.
	attack := math.Exp(-1 / (.003 * rate))
	rel := math.Exp(-1 / (.045 * rate))
	for j := n - 1; j >= 0; j-- {
		k := start + j
		peak := max(math.Abs(float64(r.l[k])), math.Abs(float64(r.r[k])))
		target := 1 / max(1, peak)
		need = min(target, 1-(1-need)*attack)
		envelope[j] = need
	}
	gain := 1.
	for j := 0; j < n; j++ {
		k := start + j
		peak := max(math.Abs(float64(r.l[k])), math.Abs(float64(r.r[k])))
		target := 1 / max(1, peak)
		gain = min(envelope[j], 1-(1-gain)*rel)
		// Meet the dry waveform at the edges even after a loud last beat, without
		// introducing any over-range samples. Most audio never engages the limiter.
		edge := 1 - smooth(0, .006, min(float64(j), float64(n-1-j))/rate)
		g := min(target, max(gain, edge))
		r.l[k] *= float32(g)
		r.r[k] *= float32(g)
	}
	// Source PCM is normally strictly bounded. Also guard conversion rounding.
	for j := range r.l {
		r.l[j] = clamp32(r.l[j])
		r.r[j] = clamp32(r.r[j])
	}
}
func clamp32(x float32) float32 { return min(1, max(-1, x)) }

func renderTransition(a, b pcm, c cue) pcm {
	p, _, _ := renderMix(a, b, analysis{}, analysis{}, c, true)
	return p
}

func mixResult(t *api, dir string, args []string, audition bool) (map[string]any, string, error) {
	if len(args) != 3 && len(args) != 4 {
		return nil, "", errors.New("select two local WAV, MP3 or FLAC tracks and a new preview WAV destination")
	}
	window := 20
	if len(args) == 4 {
		value, err := strconv.Atoi(args[3])
		if err != nil || value < 12 || value > 30 {
			return nil, "", errors.New("analysis window must be 12 to 30 seconds")
		}
		window = value
	}
	a, base, e := audioWindow(args[0], window*rate, true)
	if e != nil {
		return nil, "", e
	}
	b, _, e := audioWindow(args[1], window*rate, false)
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
	p, lead, tail := renderMix(a, b, x, y, c, audition)
	if e = writeNewWAV(args[2], p); e != nil {
		return nil, "", e
	}
	start := base + c.outSec - lead
	inEnd := c.inSec + c.incomingOffset(c.transitionSeconds()+tail)
	pitch := "unaltered"
	if c.speed != 1 {
		pitch = "varispeed"
	}
	result := map[string]any{
		"planVersion": 2, "mode": c.label(), "modeId": c.mode, "beatMatched": c.mode == modeBlend, "confidence": c.confidence,
		"outgoingBpm": x.bpm, "incomingBpm": y.bpm, "tempoOctave": c.octave, "pitchMode": pitch,
		"incomingSpeed": c.speed, "endSpeed": 1, "tempoReleaseSeconds": c.release,
		"outgoingCueSeconds": base + c.outSec, "incomingCueSeconds": c.inSec,
		"outgoingStartSeconds": base + c.outSec, "outgoingEndSeconds": base + c.outSec + c.length,
		"incomingStartSeconds": c.inSec, "incomingEndSeconds": c.inSec + c.incomingOffset(c.transitionSeconds()),
		"clipStartOutgoingSeconds": start, "clipResumeIncomingSeconds": inEnd,
		"overlapSeconds": c.length, "transitionSeconds": c.transitionSeconds(), "bassSwapSeconds": c.bassSwap, "vocalSwapSeconds": c.vocalSwap,
		"previewLeadSeconds": lead, "previewTailSeconds": tail, "secondsRendered": float64(len(p.l)) / rate,
	}
	msg := fmt.Sprintf("%s · %.1f%% grid-fit score · %.2f-second handover. Original files unchanged.", c.label(), 100*c.confidence, c.length)
	if c.speed != 1 {
		msg += fmt.Sprintf(" Incoming pitch follows %.1f%% rate adjustment during the blend; resumes at original speed.", 100*(c.speed-1))
	}
	return result, msg, nil
}
func mixPreview(t *api, dir string, args []string) (map[string]any, string, error) {
	return mixResult(t, dir, args, true)
}
