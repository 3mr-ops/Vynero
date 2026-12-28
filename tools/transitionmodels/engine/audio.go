//go:build (windows || linux) && amd64

package engine

import (
	"encoding/binary"
	"errors"
	"math"
	"math/cmplx"
	"math/rand"
	"os"
	"sort"
)

const rate = 44100

type pcm struct{ l, r []float32 }

func generated(n int) pcm {
	a := pcm{make([]float32, n), make([]float32, n)}
	g := rand.New(rand.NewSource(42))
	for i := range a.l {
		u := float64(i%(rate/2)) / rate
		amp := .55
		if i/(rate/2)%4 == 0 {
			amp = .95
		}
		click := amp * math.Exp(-u*54) * (math.Sin(2*math.Pi*70*u) + .35*(2*g.Float64()-1))
		a.l[i] = float32(.62 * click)
		a.r[i] = float32(.58 * click)
	}
	return a
}

func mirror(i, n int) int {
	if n <= 1 {
		return 0
	}
	p := 2*n - 2
	i %= p
	if i < 0 {
		i += p
	}
	if i >= n {
		i = p - i
	}
	return i
}

type transform struct {
	n   int
	bit []int
	w   []complex128
}

func newFFT(n int) transform {
	t := transform{n, make([]int, n), make([]complex128, n/2)}
	for i := 1; i < n; i++ {
		t.bit[i] = (t.bit[i>>1] >> 1) | ((i & 1) * (n >> 1))
	}
	for i := range t.w {
		t.w[i] = cmplx.Rect(1, -2*math.Pi*float64(i)/float64(n))
	}
	return t
}
func (t transform) run(b []complex128, inv bool) {
	for i, j := range t.bit {
		if i < j {
			b[i], b[j] = b[j], b[i]
		}
	}
	for l := 2; l <= len(b); l *= 2 {
		for start := 0; start < len(b); start += l {
			for k := 0; k < l/2; k++ {
				w := t.w[k*len(b)/l]
				if inv {
					w = cmplx.Conj(w)
				}
				i := start + k
				j := i + l/2
				v := w * b[j]
				b[j] = b[i] - v
				b[i] += v
			}
		}
	}
	if inv {
		for i := range b {
			b[i] /= complex(float64(len(b)), 0)
		}
	}
}
func frames(x []float32, n, hop, count int, hann bool, scale float64, cb func(int, []complex128)) {
	f := newFFT(n)
	b := make([]complex128, n)
	win := make([]float64, n)
	for i := range win {
		win[i] = scale
		if hann {
			win[i] *= .5 - .5*math.Cos(2*math.Pi*float64(i)/float64(n))
		}
	}
	for j := 0; j < count; j++ {
		for k := range b {
			b[k] = complex(float64(x[mirror(j*hop-n/2+k, len(x))])*win[k], 0)
		}
		f.run(b, false)
		cb(j, b[:n/2+1])
	}
}
func mel(hz float64) float64 {
	if hz < 1000 {
		return hz * 3 / 200
	}
	return 15 + math.Log(hz/1000)/(math.Log(6.4)/27)
}
func hz(m float64) float64 {
	if m < 15 {
		return m * 200 / 3
	}
	return 1000 * math.Exp((m-15)*math.Log(6.4)/27)
}
func beatInput(a pcm) field { // antialias before 2:1 decimation; original upstream uses 22.05 kHz mono
	mono := make([]float32, (len(a.l)+1)/2)
	const rad = 32
	var fir [2*rad + 1]float64
	sum := 0.
	for k := -rad; k <= rad; k++ {
		v := .48
		if k != 0 {
			v = math.Sin(.48*math.Pi*float64(k)) / (math.Pi * float64(k))
		}
		v *= .42 + .5*math.Cos(math.Pi*float64(k)/rad) + .08*math.Cos(2*math.Pi*float64(k)/rad)
		fir[k+rad] = v
		sum += v
	}
	for i := range mono {
		v := 0.
		for k := -rad; k <= rad; k++ {
			j := mirror(2*i+k, len(a.l))
			v += fir[k+rad] * float64((a.l[j]+a.r[j])/2)
		}
		mono[i] = float32(v / sum)
	}
	n := 1 + len(mono)/441
	y := make([]float32, 128*n)
	var edges [130]float64
	for i := range edges {
		edges[i] = hz(mel(30) + (mel(11000)-mel(30))*float64(i)/129)
	}
	type band struct {
		b int
		w float32
	}
	var bank [513][]band
	for k := 0; k <= 512; k++ {
		h := float64(k) * 22050 / 1024
		for m := 0; m < 128; m++ {
			v := math.Min((h-edges[m])/(edges[m+1]-edges[m]), (edges[m+2]-h)/(edges[m+2]-edges[m+1]))
			if v > 0 {
				bank[k] = append(bank[k], band{m, float32(v)})
			}
		}
	}
	frames(mono, 1024, 441, n, true, 1./32, func(j int, b []complex128) {
		row := y[j*128 : (j+1)*128]
		for k, z := range b {
			v := float32(cmplx.Abs(z))
			for _, m := range bank[k] {
				row[m.b] += v * m.w
			}
		}
		for i := range row {
			row[i] = float32(math.Log1p(float64(1000 * row[i])))
		}
	})
	return field{"input_spectrogram", []int64{1, int64(n), 128}, y}
}
func peaks(x []float32) []float64 {
	p := []float64{}
	for i := 1; i < len(x)-1; i++ {
		if x[i] <= 0 || x[i] <= x[i-1] || x[i] < x[i+1] {
			continue
		}
		ok := true
		for j := max(0, i-3); j <= min(len(x)-1, i+3); j++ {
			if x[j] > x[i] {
				ok = false
				break
			}
		}
		if ok {
			// Local parabolic interpolation removes the 20 ms feature-grid quantization.
			l, m, r := float64(x[i-1]), float64(x[i]), float64(x[i+1])
			den := l - 2*m + r
			shift := 0.
			if den < 0 {
				shift = clamp(.5*(l-r)/den, -.5, .5)
			}
			p = append(p, (float64(i)+shift)/50)
		}
	}
	return p
}

// Estimate a pulse period by scoring the observed adjacent intervals. A missed
// event may occupy two beats, but carries much less weight than a direct hit.
// This avoids halving/doubling the pulse merely because a few peaks are absent.
func tempo(events []float64) float64 {
	if len(events) < 5 {
		return 0
	}
	gaps := make([]float64, 0, len(events))
	for j := 1; j < len(events); j++ {
		gaps = append(gaps, events[j]-events[j-1])
	}
	best, period := 0., 0.
	for _, p := range gaps {
		if p < .25 || p > 1.5 {
			continue
		}
		s := 0.
		for _, d := range gaps {
			q := d / p
			n := math.Round(q)
			if n >= 1 && n <= 4 && math.Abs(q-n) < .2 {
				w := 1 - math.Abs(q-n)/.24
				if n > 1 {
					w *= .7 / n
				}
				s += w
			}
		}
		if s > best {
			best, period = s, p
		}
	}
	if period == 0 || best/float64(len(gaps)) < .42 {
		return 0
	}
	corrected := make([]float64, 0, len(gaps))
	for _, d := range gaps {
		n := math.Round(d / period)
		if n >= 1 && n <= 4 && math.Abs(d/period-n) < .16 {
			corrected = append(corrected, d/n)
		}
	}
	if len(corrected) < 3 {
		return 0
	}
	sort.Float64s(corrected)
	mid := len(corrected) / 2
	bestP := corrected[mid]
	if len(corrected)%2 == 0 {
		bestP = (corrected[mid-1] + corrected[mid]) / 2
	}
	return math.Round(600/bestP) / 10
}

type analysis struct {
	beats, down, voice, loud []float64
	bpm, strength            float64
}

func automix(t *api, dir string, a pcm) (analysis, error) {
	var r analysis
	in := beatInput(a)
	n := int(in.shape[1])
	o := []field{{"beat", []int64{1, int64(n)}, make([]float32, n)}, {"downbeat", []int64{1, int64(n)}, make([]float32, n)}}
	if e := t.eval(dir, beat, in, o); e != nil {
		return r, e
	}
	r.beats = peaks(o[0].data)
	r.down = peaks(o[1].data)
	r.bpm = tempo(r.beats)
	if len(r.beats) > 0 {
		val := make([]float64, 0, len(r.beats))
		for _, p := range r.beats {
			j := int(math.Round(p * 50))
			if j >= 0 && j < len(o[0].data) {
				val = append(val, float64(o[0].data[j]))
			}
		}
		if len(val) > 0 {
			sort.Float64s(val)
			r.strength = 1 / (1 + math.Exp(-val[len(val)/2]))
		}
	}

	const bins = 2049
	const width = 960
	f := 1 + len(a.l)/1024
	if f > width {
		return r, errors.New("vocal window too long")
	}
	shape := []int64{1, 2, bins, width}
	m := make([]float32, 2*bins*width)
	for c, x := range [][]float32{a.l, a.r} {
		frames(x, 4096, 1024, f, true, 1, func(j int, b []complex128) {
			for k, z := range b {
				m[(c*bins+k)*width+j] = float32(cmplx.Abs(z))
			}
		})
	}
	v := make([]float32, len(m))
	if e := t.eval(dir, voice, field{"mix_magnitude", shape, m}, []field{{"target_magnitude", shape, v}}); e != nil {
		return r, e
	}
	r.voice = make([]float64, f)
	r.loud = make([]float64, f)
	for j := range r.loud {
		sum := 0.
		n := 0
		for i := max(0, j*1024-512); i < min(len(a.l), j*1024+512); i++ {
			sum += float64(a.l[i])*float64(a.l[i]) + float64(a.r[i])*float64(a.r[i])
			n += 2
		}
		if n > 0 {
			r.loud[j] = math.Sqrt(sum / float64(n))
		}
	}

	for j := 0; j < f; j++ {
		var num, den float64
		for c := 0; c < 2; c++ {
			for k := 19; k <= 371; k++ {
				idx := (c*bins+k)*width + j
				w := float64(m[idx])
				num += math.Min(w, math.Max(0, float64(v[idx])))
				den += w
			}
		}
		if den > 1e-6 {
			r.voice[j] = num / den
		}
	}
	return r, nil
}

const stemSamples = 343980 // 7.8 s, padded to 337 * 1024 before centered STFT
func karaoke(t *api, dir string, a pcm) (pcm, pcm, error) {
	const w = 338
	const bins = 2049
	const plane = bins * w
	const chn = 4
	const padded = 337 * 1024
	if len(a.l) > stemSamples {
		return pcm{}, pcm{}, errors.New("karaoke preview may not exceed 7.8 s")
	}
	spec := make([]float32, chn*plane)
	for c, v := range [][]float32{a.l, a.r} {
		x := make([]float32, padded)
		copy(x, v)
		frames(x, 4096, 1024, w, false, 1./64, func(j int, b []complex128) {
			for k, z := range b {
				spec[(2*c)*plane+k*w+j] = float32(real(z))
				spec[(2*c+1)*plane+k*w+j] = float32(imag(z))
			}
		})
	}
	var mean, std float64
	for _, v := range spec {
		mean += float64(v)
	}
	mean /= float64(len(spec))
	for _, v := range spec {
		q := float64(v) - mean
		std += q * q
	}
	std = math.Sqrt(std / float64(len(spec)-1))
	for i, v := range spec {
		spec[i] = float32((float64(v) - mean) / (std + 1e-5))
	}
	result := make([]float32, 4*len(spec))
	if e := t.eval(dir, stems, field{"mix_spec", []int64{1, 4, bins, w}, spec}, []field{{"stems_spec", []int64{1, 4, 4, bins, w}, result}}); e != nil {
		return pcm{}, pcm{}, e
	}
	// Sources in checkpoint order: drums, bass, other, vocals. Render the estimated
	// instruments, not a phase-cancelled or relabelled copy of the input.
	inv := newFFT(4096)
	b := make([]complex128, 4096)
	back := func(c int, voiceOnly bool) []float32 {
		out := make([]float32, len(a.l))
		cnt := make([]float32, len(a.l))
		for j := 0; j < w; j++ {
			for k := 0; k < bins; k++ {
				base := 2*c*plane + k*w + j
				var re, im float64
				for s := 0; s < 4; s++ {
					if (s == 3) != voiceOnly {
						continue
					}
					i := s*chn*plane + base
					re += float64(result[i])*std + mean
					im += float64(result[i+plane])*std + mean
				}
				b[k] = complex(re*64, im*64)
				if k > 0 && k < 2048 {
					b[4096-k] = cmplx.Conj(b[k])
				}
			}
			inv.run(b, true)
			for k, z := range b {
				i := j*1024 - 2048 + k
				if i >= 0 && i < len(out) {
					out[i] += float32(real(z))
					cnt[i]++
				}
			}
		}
		for i := range out {
			if cnt[i] > 0 {
				out[i] /= cnt[i]
			}
		}
		return out
	}
	return pcm{back(0, true), back(1, true)}, pcm{back(0, false), back(1, false)}, nil
}
func rms(a pcm) float64 {
	var v float64
	for i, l := range a.l {
		v += float64(l)*float64(l) + float64(a.r[i])*float64(a.r[i])
	}
	return math.Sqrt(v / (2 * float64(len(a.l))))
}
func writeNewWAV(path string, a pcm) error {
	if !validLocalPath(path) || !isLocalDisk(path) {
		return errors.New("select a local output file")
	}
	f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	ok := false
	defer func() {
		f.Close()
		if !ok {
			os.Remove(path)
		}
	}()
	b := make([]byte, 44+4*len(a.l))
	copy(b, "RIFF")
	binary.LittleEndian.PutUint32(b[4:], uint32(len(b)-8))
	copy(b[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:], 16)
	binary.LittleEndian.PutUint16(b[20:], 1)
	binary.LittleEndian.PutUint16(b[22:], 2)
	binary.LittleEndian.PutUint32(b[24:], rate)
	binary.LittleEndian.PutUint32(b[28:], rate*4)
	binary.LittleEndian.PutUint16(b[32:], 4)
	binary.LittleEndian.PutUint16(b[34:], 16)
	copy(b[36:], "data")
	binary.LittleEndian.PutUint32(b[40:], uint32(len(b)-44))
	for i := range a.l {
		for c, x := range []float32{a.l[i], a.r[i]} {
			s := int16(math.Round(min(1., max(-1., float64(x))) * 32767))
			binary.LittleEndian.PutUint16(b[44+4*i+2*c:], uint16(s))
		}
	}
	if _, e = f.Write(b); e != nil {
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	ok = true
	return nil
}
