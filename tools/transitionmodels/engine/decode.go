//go:build (windows || linux) && amd64

package engine

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/audio/flac"
	"github.com/egoist/mygo/audio/mp3"
)

const maxLocalAudio = 512 << 20 // only one selected file; no library scan
const maxLocalMD = 8 << 20
const maxAudioMinutes = 60
const minAudioRate = 8000
const maxAudioRate = 192000

// Decode at most the requested window, not the entire song. Codecs receive a
// bounded read-seeker with no network capability; no device/stream is opened.
func audioWindow(path string, limit int, tail bool) (result pcm, offset float64, err error) {
	defer func() {
		if recover() != nil {
			result = pcm{}
			offset = 0
			err = errors.New("invalid or damaged local audio file")
		}
	}()
	if limit < 1 || limit > 20*rate {
		return pcm{}, 0, errors.New("invalid preview window")
	}
	d, f, e := openLocalAudioDecoder(path)
	if e != nil {
		return pcm{}, 0, e
	}
	defer f.Close()
	sr, ch, total := d.SampleRate(), d.Channels(), d.Len()
	n := int64(limit) * int64(sr) / rate
	if total >= 0 {
		n = min(n, total)
	}
	start := int64(0)
	if tail {
		if total < 0 {
			return pcm{}, 0, errors.New("file has no known duration; cannot find its ending safely")
		}
		start = total - n
		if start > 0 {
			if e = d.SetPosition(start); e != nil {
				return pcm{}, 0, e
			}
		}
	}
	if n < int64(sr) {
		return pcm{}, 0, errors.New("audio shorter than one second")
	}
	a := pcm{make([]float32, int(n)), make([]float32, int(n))}
	buf := make([]float32, 4096*ch)
	read := 0
	for read < len(a.l) {
		samples, e := d.Read(buf[:min(len(buf), (len(a.l)-read)*ch)])
		if samples < 0 || samples%ch != 0 || samples > len(buf) || samples > (len(a.l)-read)*ch {
			return pcm{}, 0, errors.New("invalid decoded sample count")
		}
		for j := 0; j < samples; j += ch {
			x := buf[j]
			y := buf[j+ch-1]
			if math.IsNaN(float64(x)) || math.IsNaN(float64(y)) || math.IsInf(float64(x), 0) || math.IsInf(float64(y), 0) {
				return pcm{}, 0, errors.New("audio contains invalid sample values")
			}
			a.l[read] = max(-1, min(x, 1))
			a.r[read] = max(-1, min(y, 1))
			read++
		}
		if e != nil && e != io.EOF {
			return pcm{}, 0, e
		}
		if samples == 0 || e == io.EOF {
			break
		}
	}
	if read < sr || total >= 0 && int64(read) != n {
		return pcm{}, 0, errors.New("audio data is truncated")
	}
	a.l = a.l[:read]
	a.r = a.r[:read]
	return resamplePCM(a, sr, limit), float64(start) / float64(sr), nil
}

func openLocalAudioDecoder(path string) (audio.Decoder, *os.File, error) {
	if !validLocalPath(path) || !isLocalDisk(path) || !localAudioAttributes(path) {
		return nil, nil, errors.New("select an ordinary local WAV, MP3 or FLAC audio file (no links or online-only files)")
	}
	st, e := os.Lstat(path)
	if e != nil {
		return nil, nil, e
	}
	if !st.Mode().IsRegular() || st.Size() < 16 || st.Size() > maxLocalAudio {
		return nil, nil, errors.New("select a regular audio file under 512 MiB")
	}
	f, e := os.Open(path)
	if e != nil {
		return nil, nil, e
	}
	keep := false
	defer func() {
		if !keep {
			f.Close()
		}
	}()
	now, e := f.Stat()
	if e != nil || !now.Mode().IsRegular() || !os.SameFile(st, now) {
		return nil, nil, errors.New("audio file changed while opening")
	}
	file := io.NewSectionReader(f, 0, now.Size())
	var d audio.Decoder
	switch strings.ToLower(filepath.Ext(path)) {
	case ".wav":
		if e = checkWAV(file, now.Size()); e != nil {
			return nil, nil, e
		}
		d, _, e = audio.NewDecoder(file)
	case ".mp3":
		p, er := id3Start(file, now.Size())
		if er != nil {
			return nil, nil, er
		}
		var b [2]byte
		if _, er = file.ReadAt(b[:], p); er != nil || b[0] != 255 || b[1]&224 != 224 {
			return nil, nil, errors.New("invalid local MP3")
		}
		d, e = mp3.NewDecoder(file)
	case ".flac":
		if e = checkFLAC(file, now.Size()); e != nil {
			return nil, nil, e
		}
		d, e = flac.NewDecoder(file)
	default:
		return nil, nil, errors.New("unsupported local format; choose WAV, MP3 or FLAC")
	}
	if e != nil {
		return nil, nil, fmt.Errorf("could not decode local audio: %w", e)
	}
	sr, ch := d.SampleRate(), d.Channels()
	if sr < minAudioRate || sr > maxAudioRate || (ch != 1 && ch != 2) {
		return nil, nil, errors.New("choose mono or stereo audio at 8–192 kHz")
	}
	total := d.Len()
	if total > int64(sr)*maxAudioMinutes*60 {
		return nil, nil, errors.New("audio is longer than 60 minutes")
	}
	keep = true
	return d, f, nil

}

func id3Start(r io.ReaderAt, size int64) (int64, error) {
	var h [10]byte
	if _, e := r.ReadAt(h[:], 0); e != nil {
		return 0, e
	}
	if string(h[:3]) != "ID3" {
		return 0, nil
	}
	for _, v := range h[6:] {
		if v > 127 {
			return 0, errors.New("invalid ID3 size")
		}
	}
	n := int64(h[6])<<21 | int64(h[7])<<14 | int64(h[8])<<7 | int64(h[9])
	n += 10
	if n > maxLocalMD || n > size-4 {
		return 0, errors.New("oversized or truncated audio metadata")
	}
	return n, nil
}

// Limit FLAC's metadata before the existing decoder allocates its header.
// Check its actual channel count: the downstream stereo adapter would hide it.
func checkFLAC(r io.ReaderAt, size int64) error {
	p, e := id3Start(r, size)
	if e != nil {
		return e
	}
	var h [4]byte
	if _, e = r.ReadAt(h[:], p); e != nil || string(h[:]) != "fLaC" {
		return errors.New("invalid local FLAC")
	}
	p += 4
	metaStart := p
	for i := 0; i < 256; i++ {
		if _, e = r.ReadAt(h[:], p); e != nil {
			return e
		}
		n := int64(h[1])<<16 | int64(h[2])<<8 | int64(h[3])
		p += 4
		if p+n > size || p+n-metaStart > maxLocalMD {
			return errors.New("oversized or truncated FLAC metadata")
		}
		if i == 0 {
			if h[0]&127 != 0 || n != 34 {
				return errors.New("missing FLAC streaminfo")
			}
			var info [34]byte
			if _, e = r.ReadAt(info[:], p); e != nil {
				return e
			}
			s := int(info[10])<<12 | int(info[11])<<4 | int(info[12])>>4
			ch := 1 + int((info[12]>>1)&7)
			if s < minAudioRate || s > maxAudioRate || ch > 2 {
				return errors.New("FLAC must be mono or stereo at 8–192 kHz")
			}
		}
		p += n
		if h[0]&128 != 0 {
			return nil
		}
	}
	return errors.New("too many FLAC metadata blocks")
}

// Validate declared WAV boundaries, format and alignment before MyGo parses
// the local PCM samples (including 24-bit and float files).
func checkWAV(r io.ReaderAt, size int64) error {
	var h [12]byte
	if _, e := r.ReadAt(h[:], 0); e != nil || string(h[:4]) != "RIFF" || string(h[8:]) != "WAVE" {
		return errors.New("invalid local RIFF WAV")
	}
	end := 8 + int64(binary.LittleEndian.Uint32(h[4:]))
	if end > size || end < 12 {
		return errors.New("invalid WAV length")
	}
	align := 0
	for i, p := 0, int64(12); i < 256 && p < end; i++ {
		var c [8]byte
		if _, e := r.ReadAt(c[:], p); e != nil {
			return e
		}
		n := int64(binary.LittleEndian.Uint32(c[4:]))
		p += 8
		if p+n > end {
			return errors.New("truncated WAV chunk")
		}
		switch string(c[:4]) {
		case "fmt ":
			if n < 16 || n > 1<<16 {
				return errors.New("invalid WAV fmt")
			}
			var b [64]byte
			if _, e := r.ReadAt(b[:min(64, n)], p); e != nil {
				return e
			}
			enc := binary.LittleEndian.Uint16(b[:])
			ch := int(binary.LittleEndian.Uint16(b[2:]))
			s := int(binary.LittleEndian.Uint32(b[4:]))
			bits := int(binary.LittleEndian.Uint16(b[14:]))
			a := int(binary.LittleEndian.Uint16(b[12:]))
			if enc == 0xfffe {
				if n < 40 || binary.LittleEndian.Uint16(b[16:]) < 22 || !bytes.Equal(b[26:40], []byte{0, 0, 0, 0, 16, 0, 128, 0, 0, 170, 0, 56, 155, 113}) {
					return errors.New("unsupported WAV subtype")
				}
				enc = binary.LittleEndian.Uint16(b[24:])
			}
			if (ch != 1 && ch != 2) || s < minAudioRate || s > maxAudioRate || a != bits/8*ch || a < 1 || !((enc == 1 && (bits == 8 || bits == 16 || bits == 24 || bits == 32)) || (enc == 3 && (bits == 32 || bits == 64))) {
				return errors.New("WAV must contain mono/stereo PCM or float audio at 8–192 kHz")
			}
			align = a
		case "data":
			if align == 0 || n < 1 || n%int64(align) != 0 {
				return errors.New("invalid WAV data alignment")
			}
			return nil
		}
		p += n + (n & 1)
	}
	return errors.New("missing WAV sample data")
}

// Small polyphase windowed-sinc frontend. Limit the destination to the
// requested 44.1-kHz window and suppress aliases when reducing a higher rate.
func resamplePCM(a pcm, src, limit int) pcm {
	n := min(limit, int(int64(len(a.l))*rate/int64(src)))
	if src == rate {
		return pcm{a.l[:n], a.r[:n]}
	}
	out := pcm{make([]float32, n), make([]float32, n)}
	step := float64(src) / rate
	reach := int(math.Ceil(24 * max(1, step)))
	cutoff := 0.96 / max(1, step)
	const phases = 256
	table := make([][]float64, phases)
	for p := 0; p < phases; p++ {
		f := float64(p) / phases
		w := make([]float64, reach*2+1)
		sum := 0.
		for k := -reach; k <= reach; k++ {
			x := float64(k) - f
			v := 0.
			if math.Abs(x) <= float64(reach) {
				v = cutoff
				if x != 0 {
					v = math.Sin(math.Pi*x*cutoff) / (math.Pi * x)
				}
				v *= 0.42 + 0.5*math.Cos(math.Pi*x/float64(reach)) + .08*math.Cos(2*math.Pi*x/float64(reach))
			}
			w[k+reach] = v
			sum += v
		}
		for j := range w {
			w[j] /= sum
		}
		table[p] = w
	}
	for i := range out.l {
		x := float64(i) * step
		center := int(x)
		p := int(math.Round((x - float64(center)) * phases))
		if p == phases {
			center++
			p = 0
		}
		w := table[p]
		var l, r float64
		for k, v := range w {
			j := center + k - reach
			if j < 0 || j >= len(a.l) {
				j = mirror(j, len(a.l))
			}
			l += v * float64(a.l[j])
			r += v * float64(a.r[j])
		}
		out.l[i] = float32(max(-1, min(1, l)))
		out.r[i] = float32(max(-1, min(1, r)))
	}
	return out
}
