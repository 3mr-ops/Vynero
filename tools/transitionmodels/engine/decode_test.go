//go:build (windows || linux) && amd64

package engine

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"
)

// Encode a non-musical 440 Hz reference tone as a 24-bit or floating-point WAV,
// since codecs must return true samples, not merely accept the extension.
func toneWAV(t *testing.T, enc, bits, sr int) string {
	t.Helper()
	n := sr * 3
	stride := bits / 8
	file := make([]byte, 44+n*stride)
	copy(file, "RIFF")
	binary.LittleEndian.PutUint32(file[4:], uint32(len(file)-8))
	copy(file[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(file[16:], 16)
	binary.LittleEndian.PutUint16(file[20:], uint16(enc))
	binary.LittleEndian.PutUint16(file[22:], 1)
	binary.LittleEndian.PutUint32(file[24:], uint32(sr))
	binary.LittleEndian.PutUint32(file[28:], uint32(sr*stride))
	binary.LittleEndian.PutUint16(file[32:], uint16(stride))
	binary.LittleEndian.PutUint16(file[34:], uint16(bits))
	copy(file[36:], "data")
	binary.LittleEndian.PutUint32(file[40:], uint32(n*stride))
	for i := range n {
		x := .1 * math.Sin(float64(i)*2*math.Pi*440/float64(sr))
		p := file[44+i*stride:]
		if enc == 3 {
			binary.LittleEndian.PutUint32(p, math.Float32bits(float32(x)))
		} else {
			u := uint32(int32(x * 8388607))
			p[0], p[1], p[2] = byte(u), byte(u>>8), byte(u>>16)
		}
	}
	path := filepath.Join(t.TempDir(), "signal.wav")
	if err := os.WriteFile(path, file, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}
func assertTone(t *testing.T, a pcm) {
	t.Helper()
	if len(a.l) != rate || len(a.r) != rate {
		t.Fatalf("resampled length %d", len(a.l))
	}
	r := rms(a)
	if r < .035 || r > .09 {
		t.Fatalf("unexpected amplitude %f", r)
	}
	peaks := 0
	for i := rate / 8; i < rate-rate/8; i++ {
		if a.l[i-1] < 0 && a.l[i] >= 0 {
			peaks++
		}
	}
	if peaks < 326 || peaks > 334 {
		t.Fatalf("440Hz pitch lost: %d crossings in 0.75 seconds", peaks)
	}
	for i, x := range a.l {
		if x != a.r[i] {
			t.Fatal("mono must duplicate to stereo")
		}
	}
}
func TestLocalPCMFormats(t *testing.T) {
	for _, c := range []struct{ enc, bits, sr int }{{1, 24, 48000}, {3, 32, 96000}, {1, 24, 22050}} {
		p := toneWAV(t, c.enc, c.bits, c.sr)
		for _, tail := range []bool{false, true} {
			a, off, e := audioWindow(p, rate, tail)
			if e != nil {
				t.Fatal(e)
			}
			assertTone(t, a)
			if tail && math.Abs(off-2) > .001 {
				t.Fatal(off)
			}
		}
	}
}
func TestLocalCompressedFormats(t *testing.T) {
	for _, name := range []string{"synthetic-tone.flac", "synthetic-tone.mp3"} {
		p, e := filepath.Abs(filepath.Join("..", "testdata", name))
		if e != nil {
			t.Fatal(e)
		}
		for _, tail := range []bool{false, true} {
			a, off, e := audioWindow(p, rate, tail)
			if e != nil {
				t.Fatalf("%s tail=%v: %v", name, tail, e)
			}
			assertTone(t, a)
			if tail && (off < 1.38 || off > 1.45) {
				t.Fatal(name, off)
			}
		}
	}
}
func TestResampleSuppressesHighFrequencyAlias(t *testing.T) {
	sr := 96000
	a := pcm{make([]float32, sr), make([]float32, sr)}
	for i := range a.l {
		a.l[i] = float32(.8 * math.Sin(float64(i)*2*math.Pi*35000/float64(sr)))
		a.r[i] = a.l[i]
	}
	b := resamplePCM(a, sr, rate)
	b.l = b.l[1000 : rate-1000]
	b.r = b.r[1000 : rate-1000]
	if rms(b) > .002 {
		t.Fatalf("out-of-band alias %f", rms(b))
	}
}
func TestRejectOversizedMetadataAndUnselectedLinks(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "bad.mp3")
	h := make([]byte, 32)
	copy(h, "ID3")
	h[6] = 127
	h[7] = 127
	h[8] = 127
	h[9] = 127
	if e := os.WriteFile(p, h, 0600); e != nil {
		t.Fatal(e)
	}
	if _, _, e := audioWindow(p, rate, false); e == nil {
		t.Fatal("accepted oversized tag")
	}
	p = toneWAV(t, 1, 24, 48000)
	link := filepath.Join(dir, "link.wav")
	if e := os.Symlink(p, link); e == nil {
		if _, _, e = audioWindow(link, rate, false); e == nil {
			t.Fatal("accepted symbolic link")
		}
	}
}
