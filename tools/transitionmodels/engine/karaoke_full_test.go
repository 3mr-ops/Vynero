//go:build (windows || linux) && amd64

package engine

import (
	"context"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestFullKaraokeWindows(t *testing.T) {
	b := t.TempDir()
	src, dst := filepath.Join(b, "source.wav"), filepath.Join(b, "packed.wav")
	a := generated(15*rate + rate/3)
	if e := writeNewWAV(src, a); e != nil {
		t.Fatal(e)
	}
	original, _ := os.ReadFile(src)
	calls := 0
	n, e := renderKaraokeFull(context.Background(), src, dst, func(in pcm) (pcm, error) {
		calls++
		gain := float32(calls) * .1
		if len(in.l) > stemSamples {
			t.Fatal("unbounded model window")
		}
		out := pcm{make([]float32, len(in.l)), make([]float32, len(in.r))}
		for i := range in.l {
			out.l[i] = gain
			out.r[i] = gain
		}
		return out, nil
	})
	if e != nil || n != len(a.l) || calls != 3 {
		t.Fatalf("frames=%d calls=%d err=%v", n, calls, e)
	}
	raw, e := os.ReadFile(dst)
	if e != nil {
		t.Fatal(e)
	}
	if len(raw) != 68+8*n || string(raw[:4]) != "RIFF" || binary.LittleEndian.Uint32(raw[64:]) != uint32(n*8) {
		t.Fatal("invalid packed output")
	}
	le := binary.LittleEndian
	at := func(j, c int) float64 { return float64(int16(le.Uint16(raw[68+j*8+c*2:]))) / 32767 }
	for j := 0; j < n; j++ {
		if math.Abs(at(j, 0)-float64(int16(le.Uint16(original[44+j*4:])))/32768) > .0001 {
			t.Fatalf("original altered at %d", j)
		}
		if j > 0 && math.Abs(at(j, 2)-at(j-1, 2)) > .0002 {
			t.Fatalf("visible overlap seam at %d", j)
		}
	}
	if math.Abs(at(n-1, 2)-.3) > .001 {
		t.Fatal("last window omitted")
	}
	after, _ := os.ReadFile(src)
	if string(after) != string(original) {
		t.Fatal("modified original")
	}
	// User cancel mid-render closes the output and removes incomplete file.
	ctx, cancel := context.WithCancel(context.Background())
	dst = filepath.Join(b, "cancel.wav")
	_, e = renderKaraokeFull(ctx, src, dst, func(in pcm) (pcm, error) { cancel(); return in, nil })
	if !errors.Is(e, context.Canceled) {
		t.Fatalf("unexpected cancel: %v", e)
	}
	if _, e = os.Stat(dst); !os.IsNotExist(e) {
		t.Fatal("partial output survived")
	}
}
func TestFullKaraokeRealModel(t *testing.T) {
	dir := os.Getenv("VYNERO_TEST_MODEL_DIR")
	if dir == "" {
		t.Skip("requires existing verified local model fixture")
	}
	t.Setenv("VYNERO_MODEL_DIR", dir)
	src, dst := filepath.Join(t.TempDir(), "song.wav"), filepath.Join(t.TempDir(), "output.wav")
	// 8.3 sec forces a genuine second inference window.
	if e := writeNewWAV(src, generated(8*rate+rate/3)); e != nil {
		t.Fatal(e)
	}
	r, e := dispatch(context.Background(), []string{"karaoke-full", src, dst}, "")
	if e != nil || !r.OK || r.Results["frames"] != 8*rate+rate/3 {
		t.Fatalf("full real model: %+v %v", r, e)
	}
	b, e := os.ReadFile(dst)
	if e != nil {
		t.Fatal(e)
	}
	var energy, difference float64
	for j := 68; j < len(b); j += 8 {
		a := float64(int16(binary.LittleEndian.Uint16(b[j:])))
		i := float64(int16(binary.LittleEndian.Uint16(b[j+4:])))
		energy += i * i
		difference += (a - i) * (a - i)
	}
	if energy < 100 || difference < 100 {
		t.Fatal("model produced silent or unchanged output")
	}
	t.Logf("Real SCNet full-song job: %v frames, %.3f seconds, %v ms", r.Results["frames"], r.Results["secondsAnalyzed"], r.Results["elapsedMs"])
}
