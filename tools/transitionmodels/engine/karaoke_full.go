//go:build (windows || linux) && amd64

package engine

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os"
)

// An explicit full-song job streams overlapping 7.8-second model windows.
// The output is quad PCM: front L/R = original, rear L/R = accompaniment,
// not a surround sound mix. These four channels must be routed by the player.
// A 20-minute ceiling bounds a single temporary asset to 423.4 MB.
const karaokeMaxFrames = 20 * 60 * rate
const karaokeOverlap = rate
const karaokeHop = stemSamples - karaokeOverlap
const karaokeHeaderSize = 68

func karaokeHeader(n int) []byte {
	b := make([]byte, karaokeHeaderSize)
	copy(b, "RIFF")
	binary.LittleEndian.PutUint32(b[4:], uint32(len(b)-8+n*8))
	copy(b[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:], 40)
	binary.LittleEndian.PutUint16(b[20:], 0xfffe)
	binary.LittleEndian.PutUint16(b[22:], 4)
	binary.LittleEndian.PutUint32(b[24:], rate)
	binary.LittleEndian.PutUint32(b[28:], rate*8)
	binary.LittleEndian.PutUint16(b[32:], 8)
	binary.LittleEndian.PutUint16(b[34:], 16)
	binary.LittleEndian.PutUint16(b[36:], 22)
	binary.LittleEndian.PutUint16(b[38:], 16)
	binary.LittleEndian.PutUint32(b[40:], 0x33)
	copy(b[44:], []byte{1, 0, 0, 0, 0, 0, 16, 0, 128, 0, 0, 170, 0, 56, 155, 113})
	copy(b[60:], "data")
	binary.LittleEndian.PutUint32(b[64:], uint32(n*8))
	return b
}
func karaokeWrite(w io.Writer, a, i pcm, n int) error {
	b := make([]byte, n*8)
	for j := 0; j < n; j++ {
		for k, x := range [4]float32{a.l[j], a.r[j], i.l[j], i.r[j]} {
			if math.IsNaN(float64(x)) || math.IsInf(float64(x), 0) {
				return errors.New("invalid separated sample")
			}
			binary.LittleEndian.PutUint16(b[j*8+k*2:], uint16(int16(math.Round(float64(max(-1, min(1, x)))*32767))))
		}
	}
	_, err := w.Write(b)
	return err
}
func karaokeBlend(current, previous pcm) {
	n := min(len(previous.l), len(current.l))
	for i := range n {
		u := float32(.5 - .5*math.Cos(math.Pi*float64(i)/float64(max(1, n-1))))
		current.l[i] = (1-u)*previous.l[i] + u*current.l[i]
		current.r[i] = (1-u)*previous.r[i] + u*current.r[i]
	}
}
func renderKaraokeFull(ctx context.Context, src, dst string, separate func(pcm) (pcm, error)) (n int, err error) {
	defer func() {
		if recover() != nil {
			n = 0
			err = errors.New("could not decode full local song")
		}
	}()
	d, in, e := openLocalAudioDecoder(src)
	if e != nil {
		return 0, e
	}
	defer in.Close()
	sr, ch, total := d.SampleRate(), d.Channels(), d.Len()
	if total < int64(sr) || total > int64(sr)*20*60 {
		return 0, errors.New("choose a local song of known duration between one second and 20 minutes")
	}
	n = int(total * rate / int64(sr))
	if n < rate || n > karaokeMaxFrames || !validLocalPath(dst) || !isLocalDisk(dst) {
		return 0, errors.New("invalid full Karaoke job")
	}
	out, e := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return 0, e
	}
	ok := false
	defer func() {
		out.Close()
		if !ok {
			os.Remove(dst)
		}
	}()
	if _, e = out.Write(karaokeHeader(n)); e != nil {
		return 0, e
	}
	// Keep the tail needed by the next source window. Decoder is read
	// sequentially; compressed tracks are not restarted or repeatedly sought.
	var source, prevInput, prevOutput pcm
	var sourceStart, read int64
	buf := make([]float32, 4096*ch)
	for start := 0; start < n; start += karaokeHop {
		if e = ctx.Err(); e != nil {
			return 0, e
		}
		end := min(n, start+stemSamples)
		lo := int64(start) * int64(sr) / rate
		hi := min(total, (int64(end)*int64(sr)+rate-1)/rate)
		drop := int(lo - sourceStart)
		if drop < 0 || drop > len(source.l) {
			return 0, errors.New("invalid local decoder overlap")
		}
		source.l = append(source.l[:0], source.l[drop:]...)
		source.r = append(source.r[:0], source.r[drop:]...)
		sourceStart = lo
		for read < hi {
			if e = ctx.Err(); e != nil {
				return 0, e
			}
			want := int(min(int64(len(buf)), (hi-read)*int64(ch)))
			count, readErr := d.Read(buf[:want])
			if count <= 0 || count > want || count%ch != 0 {
				return 0, errors.New("truncated local song")
			}
			for j := 0; j < count; j += ch {
				l, r := buf[j], buf[j+ch-1]
				if math.IsNaN(float64(l)) || math.IsNaN(float64(r)) || math.IsInf(float64(l), 0) || math.IsInf(float64(r), 0) {
					return 0, errors.New("invalid decoded sample")
				}
				source.l = append(source.l, max(-1, min(1, l)))
				source.r = append(source.r, max(-1, min(1, r)))
			}
			read += int64(count / ch)
			if readErr != nil && !(readErr == io.EOF && read == hi) {
				return 0, readErr
			}
		}
		input := resamplePCM(source, sr, end-start)
		// At unusual source sample rates rounding can produce an extra sample
		// but must never omit a frame in the synchronized output.
		if len(input.l) != end-start {
			return 0, errors.New("invalid resampled window length")
		}
		// When the source is 44.1kHz resamplePCM would alias the reused buffer.
		input = pcm{append([]float32(nil), input.l...), append([]float32(nil), input.r...)}
		instrument, e := separate(input)
		if e != nil {
			return 0, e
		}
		if len(instrument.l) != len(input.l) || len(instrument.r) != len(input.r) {
			return 0, errors.New("invalid separated window")
		}
		karaokeBlend(input, prevInput)
		karaokeBlend(instrument, prevOutput)
		emit := end - start
		if end < n {
			emit = karaokeHop
		}
		if e = ctx.Err(); e != nil {
			return 0, e
		}
		if e = karaokeWrite(out, input, instrument, emit); e != nil {
			return 0, e
		}
		if end == n {
			break
		}
		prevInput = pcm{input.l[emit:], input.r[emit:]}
		prevOutput = pcm{instrument.l[emit:], instrument.r[emit:]}
	}
	if e = out.Close(); e != nil {
		return 0, e
	}
	ok = true
	return n, nil
}
