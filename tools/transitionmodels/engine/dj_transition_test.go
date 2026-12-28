//go:build (windows || linux) && amd64

package engine

import (
	"context"
	"encoding/json"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"testing"
)

func regularGrid(bpm, duration, phase float64) analysis {
	a := analysis{bpm: bpm, voice: make([]float64, int(duration*rate/1024)+1), strength: 1}
	p := 60 / bpm
	for j := 0; ; j++ {
		x := phase + float64(j)*p
		if x >= duration {
			break
		}
		if x >= 0 {
			a.beats = append(a.beats, x)
			if j%4 == 0 {
				a.down = append(a.down, x)
			}
		}
	}
	return a
}
func TestDJNormalizesTempoOctavesAndRejectsBadGrid(t *testing.T) {
	for _, f := range []struct{ a, b, speed, octave float64 }{{120, 60, 1, 2}, {60, 120, 1, .5}, {120, 116, 120. / 116, 1}, {120, 110, 120. / 110, 1}} {
		a, b := regularGrid(f.a, 20, .25), regularGrid(f.b, 20, .13)
		c, e := chooseCue(a, b, 20, 20)
		if e != nil || c.mode != modeBlend || math.Abs(c.speed-f.speed) > .001 || c.octave != f.octave || c.confidence < .75 {
			t.Fatalf("%+v => %+v %v", f, c, e)
		}
		if c.outSec+c.length > 20.0001 || c.inSec+c.incomingOffset(c.transitionSeconds()) > 20 || c.bassSwap <= 0 || c.bassSwap >= c.length {
			t.Fatal(c)
		}
	}
	a, b := regularGrid(120, 20, .2), regularGrid(83, 20, .3)
	c, _ := chooseCue(a, b, 20, 20)
	if c.mode != modePhraseBlend || c.length < 1 || c.length > 2.4 || c.speed != 1 || c.release != 0 {
		t.Fatal("different tempos are not falsely beatmatched", c)
	}
	b.beats = []float64{.1, .3, 1.8, 4, 8, 8.1}
	c, _ = chooseCue(a, b, 20, 20)
	if c.mode != modeSmoothFallback || c.length < 1 || c.length > 2.4 || c.speed != 1 || c.release != 0 {
		t.Fatal("unreliable grid must use bounded unwarped fallback", c)
	}
}
func TestDJCuesFavorPhrasesAndAvoidVocalCollision(t *testing.T) {
	a, b := regularGrid(120, 20, 0), regularGrid(120, 20, 0)
	base, _ := chooseCue(a, b, 20, 20)
	if base.mode != modeBlend || !near(a.down, base.outSec, .07) || !near(b.down, base.inSec, .07) {
		t.Fatal(base)
	}
	for j := range a.voice {
		a.voice[j] = 1
	}
	for j := range b.voice {
		sec := float64(j) * 1024 / rate
		if sec < 2 {
			b.voice[j] = 1
		}
	}
	c, _ := chooseCue(a, b, 20, 20)
	if c.mode != modeBlend || c.inSec < 1.5 {
		t.Fatal("the model-derived vocal curve should favor clear entrance", base, c)
	}
}
func magnitudeAt(x []float32, lo, hi int, hz float64) float64 {
	var re, im float64
	for i := lo; i < hi; i++ {
		s, c := math.Sincos(2 * math.Pi * hz * float64(i) / rate)
		re += float64(x[i]) * c
		im += float64(x[i]) * s
	}
	return 2 * math.Hypot(re, im) / float64(hi-lo)
}
func probes(seconds float64, low, mid, air float64, amp float64) pcm {
	n := int(seconds * rate)
	a := pcm{make([]float32, n), make([]float32, n)}
	for i := range a.l {
		u := float64(i) / rate
		a.l[i] = float32(amp * (math.Sin(2*math.Pi*low*u) + .25*math.Sin(2*math.Pi*mid*u) + .3*math.Sin(2*math.Pi*air*u)))
		a.r[i] = a.l[i]
	}
	return a
}
func TestDJBassExchangeAirTeaserAndContinuousResume(t *testing.T) {
	a, b := probes(12, 48, 900, 5200, .42), probes(12, 74, 1300, 6200, .42)
	aa, bb := regularGrid(120, 12, 0), regularGrid(120, 12, 0)
	c := cue{outSec: 6, inSec: 0, length: 4, speed: 1, mode: modeBlend, pulse: .5, bassSwap: 2, vocalSwap: 2, confidence: 1}
	out, lead, tail := renderMix(a, b, aa, bb, c, false)
	if lead != 0 || tail != 0 || len(out.l) != int(4*rate) {
		t.Fatal("wrong segment extent", lead, tail)
	}
	pre := int(.95 * rate)
	end := int(1.45 * rate)
	al, bl := magnitudeAt(out.l, pre, end, 48), magnitudeAt(out.l, pre, end, 74)
	ah, bh := magnitudeAt(out.l, pre, end, 5200), magnitudeAt(out.l, pre, end, 6200)
	if bl > al*.32 || bh < .03 || ah < .04 {
		t.Fatalf("before exchange should be old bass with new high-passed teaser: low A %.3f B %.3f, air A %.3f B %.3f", al, bl, ah, bh)
	}
	pre = int(2.6 * rate)
	end = int(3.1 * rate)
	al, bl = magnitudeAt(out.l, pre, end, 48), magnitudeAt(out.l, pre, end, 74)
	if al > bl*.22 {
		t.Fatalf("after exchange old bass %.3f dominates new %.3f", al, bl)
	}
	c.speed = 1.08
	c.release = .75
	out, _, _ = renderMix(a, b, aa, bb, c, false)
	if len(out.l) != int(math.Round(c.transitionSeconds()*rate)) {
		t.Fatal("rate release length")
	}
	if math.Abs(float64(out.l[0])-linear(a.l, c.outSec*rate)) > 1e-5 {
		t.Fatal("segment must begin with the original outgoing waveform")
	}
	k := len(out.l) - 1
	want := linear(b.l, (c.inSec+c.incomingOffset(float64(k)/rate))*rate)
	if math.Abs(float64(out.l[k])-want) > 1e-5 {
		t.Fatal("segment must finish with original incoming waveform")
	}
	endPos := c.incomingOffset(c.transitionSeconds())
	delta := endPos - c.incomingOffset(c.transitionSeconds()-1./rate)
	if math.Abs(delta-1./rate) > 1e-8 {
		t.Fatal("incoming speed must return to 1 before resume")
	}
	again, _, _ := renderMix(a, b, aa, bb, c, false)
	for i, v := range out.l {
		if v != again.l[i] || math.Abs(float64(v)) > 1 || math.IsNaN(float64(v)) {
			t.Fatal("nondeterministic or clipped", i, v)
		}
	}
}
func TestDJVocalActivityDucksTheLosingMidrange(t *testing.T) {
	a, b := regularGrid(120, 12, 0), regularGrid(120, 12, 0)
	for j := range a.voice {
		a.voice[j] = .9
		b.voice[j] = .9
	}
	c := cue{outSec: 5, inSec: 0, length: 4, speed: 1, mode: modeBlend, pulse: .5, bassSwap: 2, vocalSwap: 2, confidence: 1}
	active := blendGains(c, a, b, 1.8)
	cleared := blendGains(c, analysis{voice: []float64{0}}, analysis{voice: []float64{0}}, 1.8)
	if active.midB >= cleared.midB*.85 || active.lowA != cleared.lowA || active.lowB != cleared.lowB {
		t.Fatal("vocal collision must reduce incoming midrange independently of bass", active, cleared)
	}
}
func TestDJOverlapNeverExceedsPCMHeadroom(t *testing.T) {
	a, b := probes(12, 48, 900, 6200, 1.5), probes(12, 74, 1300, 5200, 1.5)
	aa, bb := regularGrid(120, 12, 0), regularGrid(120, 12, 0)
	c := cue{outSec: 6, inSec: .25, length: 4, speed: 1, mode: modeBlend, pulse: .5, bassSwap: 2, vocalSwap: 2}
	p, _, _ := renderMix(a, b, aa, bb, c, false)
	for j := range p.l {
		if math.Abs(float64(p.l[j])) > 1 || math.Abs(float64(p.r[j])) > 1 {
			t.Fatal("sample outside PCM range")
		}
	}
}

// Original test pulses only: exercise waveform→network→planner→segment
// and validate the absolute clock metadata without a music recording.
func syntheticPulse(bpm, duration float64, seed int64) pcm {
	p := 60 / bpm
	n := int(duration * rate)
	x := pcm{make([]float32, n), make([]float32, n)}
	g := rand.New(rand.NewSource(seed))
	for j := range x.l {
		t := float64(j) / rate
		k := int(t / p)
		u := t - float64(k)*p
		v := .58 * math.Exp(-u*36) * math.Sin(2*math.Pi*65*u)
		if k%4 == 0 {
			v *= 1.35
		}
		v += .15 * math.Exp(-u*95) * (2*g.Float64() - 1)
		x.l[j] = float32(v)
		x.r[j] = float32(v * .92)
	}
	return x
}
func TestDJActualONNXSegmentAndMetadata(t *testing.T) {
	dir := os.Getenv("VYNERO_TEST_MODEL_DIR")
	if dir == "" {
		t.Skip("requires separately downloaded pinned models")
	}
	t.Setenv("VYNERO_MODEL_DIR", dir)
	d := t.TempDir()
	if requested := os.Getenv("VYNERO_DJ_FIXTURE_DIR"); requested != "" {
		if !filepath.IsAbs(requested) {
			t.Fatal("absolute fixture path required")
		}
		if e := os.MkdirAll(requested, 0700); e != nil {
			t.Fatal(e)
		}
		d = requested
	}
	a, b, w := filepath.Join(d, "a.wav"), filepath.Join(d, "b.wav"), filepath.Join(d, "mix.wav")
	if e := writeNewWAV(a, syntheticPulse(120, 22, 10)); e != nil {
		t.Fatal(e)
	}
	if e := writeNewWAV(b, syntheticPulse(116, 22, 11)); e != nil {
		t.Fatal(e)
	}
	r, e := dispatch(context.Background(), []string{"mix-segment", a, b, w}, "")
	if e != nil {
		t.Fatal(e)
	}
	if !r.OK {
		t.Fatal(r)
	}
	m := r.Results
	t.Logf("actual ONNX transition: %+v", m)
	if m["beatMatched"] != true || m["modeId"] != modeBlend || m["confidence"].(float64) < .70 || math.Abs(m["outgoingBpm"].(float64)-120) > 3 || math.Abs(m["incomingBpm"].(float64)-116) > 4 {
		t.Fatal("real model did not detect the two original pulse grids", m)
	}
	if m["planVersion"] != 2 || m["previewLeadSeconds"] != float64(0) || m["previewTailSeconds"] != float64(0) || m["endSpeed"] != 1 || m["clipStartOutgoingSeconds"].(float64) < 2 || m["clipResumeIncomingSeconds"].(float64) > 20 {
		t.Fatal(m)
	}
	if math.Abs(m["secondsRendered"].(float64)-m["transitionSeconds"].(float64)) > 1./rate {
		t.Fatal("rendered time vs declared plan", m)
	}
	if _, e = os.Stat(w); e != nil {
		t.Fatal(e)
	}
	if os.Getenv("VYNERO_DJ_FIXTURE_DIR") != "" {
		blob, e := json.MarshalIndent(r, "", "  ")
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(d, "plan.json"), blob, 0600); e != nil {
			t.Fatal(e)
		}
	}
}

// In both fallback modes, verify the PCM actually changes decks over many
// frames, retains exact dry splice boundaries, and preserves source rate.
func TestDJSmoothFallbackRendersAudibleUnwarpedBlend(t *testing.T) {
	a, b := probes(12, 48, 900, 5200, .42), probes(12, 74, 1300, 6200, .42)
	aa := regularGrid(120, 12, .2)
	for _, bb := range []analysis{regularGrid(83, 12, .3), {}} {
		c, err := chooseCue(aa, bb, 12, 12)
		if err != nil || c.mode == modeBlend || c.length < 1 || c.length > 2.4 || c.speed != 1 || c.release != 0 || c.outSec+c.length > 12.0001 || c.outSec+c.length < 11.44 || c.inSec < 0 || c.inSec > .73 {
			t.Fatalf("invalid fallback: %+v %v", c, err)
		}
		if bb.bpm == 0 && (c.mode != modeSmoothFallback || c.inSec != 0 || math.Abs(c.outSec+c.length-12) > .0001) {
			t.Fatalf("weak grid lost original boundary: %+v", c)
		}
		p, lead, tail := renderMix(a, b, aa, bb, c, false)
		if lead != 0 || tail != 0 || len(p.l) != int(math.Round(c.length*rate)) {
			t.Fatal("segment extent")
		}
		if math.Abs(float64(p.l[0])-linear(a.l, c.outSec*rate)) > 1e-5 {
			t.Fatal("outgoing splice")
		}
		k := len(p.l) - 1
		if math.Abs(float64(p.l[k])-linear(b.l, (c.inSec+float64(k)/rate)*rate)) > 1e-5 {
			t.Fatal("incoming splice")
		}
		lo, hi := int(float64(k)*.42), int(float64(k)*.62)
		if magnitudeAt(p.l, lo, hi, 900) < .012 || magnitudeAt(p.l, lo, hi, 1300) < .012 {
			t.Fatal("missing audible mid-blend contribution")
		}
		for _, v := range p.l {
			if math.Abs(float64(v)) > 1 || math.IsNaN(float64(v)) {
				t.Fatal("invalid PCM")
			}
		}
	}
}

// Exercise actual model inference on two incompatible pulse grids and
// an unmetered source; none of these are existing musical recordings.
func TestDJActualONNXFallback(t *testing.T) {
	dir := os.Getenv("VYNERO_TEST_MODEL_DIR")
	if dir == "" {
		t.Skip("requires separately downloaded pinned models")
	}
	t.Setenv("VYNERO_MODEL_DIR", dir)
	for _, tc := range []struct {
		name  string
		input pcm
	}{
		{"incompatible", syntheticPulse(83, 22, 32)},
		{"unmetered", probes(8.5, 91, 352, 1490, .05)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := t.TempDir()
			a, b, w := filepath.Join(d, "a.wav"), filepath.Join(d, "b.wav"), filepath.Join(d, "mix.wav")
			original := syntheticPulse(120, 22, 24)
			if err := writeNewWAV(a, original); err != nil {
				t.Fatal(err)
			}
			if err := writeNewWAV(b, tc.input); err != nil {
				t.Fatal(err)
			}
			r, e := dispatch(context.Background(), []string{"mix-segment", a, b, w}, "")
			if e != nil || !r.OK {
				t.Fatalf("model failed: %v %v", r, e)
			}
			m := r.Results
			t.Logf("Real fallback: %s (%v to %v BPM), confidence %v, %v seconds", m["modeId"], m["outgoingBpm"], m["incomingBpm"], m["confidence"], m["transitionSeconds"])
			if m["beatMatched"] != false || (m["modeId"] != modePhraseBlend && m["modeId"] != modeSmoothFallback) || m["incomingSpeed"] != float64(1) || m["endSpeed"] != 1 || m["transitionSeconds"].(float64) < 1 || m["transitionSeconds"].(float64) > 2.5 || m["transitionSeconds"] != m["secondsRendered"] {
				t.Fatalf("invalid real fallback %v", m)
			}
			q, _, err := audioWindow(w, 3*rate, false)
			if err != nil || len(q.l) != int(math.Round(m["transitionSeconds"].(float64)*rate)) {
				t.Fatalf("rendered extent %d %v", len(q.l), err)
			}
		})
	}
}
