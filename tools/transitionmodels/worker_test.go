//go:build (windows || linux) && amd64

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestInvalidDownloadCannotReplaceVerifiedFile(t *testing.T) {
	dir := t.TempDir()
	b := []byte("trusted")
	a := asset{file: "model.onnx", size: int64(len(b)), hash: fmt.Sprintf("%x", sha256.Sum256(b))}
	if e := storeFile(dir, a, bytes.NewReader(b)); e != nil {
		t.Fatal(e)
	}
	for _, corrupt := range [][]byte{[]byte("tr"), []byte("trustex"), []byte("trusted extra")} {
		if storeFile(dir, a, bytes.NewReader(corrupt)) == nil {
			t.Fatal("corrupt accepted")
		}
		if !verified(dir, a) {
			t.Fatal("valid install replaced")
		}
	}
	v, _ := os.ReadDir(dir)
	if len(v) != 1 {
		t.Fatal("partial files left")
	}
}
func TestStatusNeverDownloadsOrCreatesCache(t *testing.T) {
	d := filepath.Join(t.TempDir(), "no-cache")
	t.Setenv("VYNERO_MODEL_DIR", d)
	r, e := dispatch(context.Background(), []string{"status"})
	if e != nil || !r.OK || r.Auto || r.Karaoke {
		t.Fatal(r, e)
	}
	if _, e = os.Stat(d); !os.IsNotExist(e) {
		t.Fatal("status wrote disk")
	}
}
func TestWaveAndOutputBoundaries(t *testing.T) {
	dir := t.TempDir()
	w := filepath.Join(dir, "input.wav")
	p := generated(rate * 3)
	if e := writeNewWAV(w, p); e != nil {
		t.Fatal(e)
	}
	if writeNewWAV(w, generated(rate)) == nil {
		t.Fatal("input overwritten")
	}
	a, offset, e := audioWindow(w, rate, true)
	if e != nil || offset != 2 || len(a.r) != rate {
		t.Fatal(offset, e)
	}
	if _, _, e = audioWindow("https://example.invalid/x.wav", rate, false); e == nil {
		t.Fatal("accepted remote")
	}
	if _, _, e = audioWindow(`\\share\x.wav`, rate, false); e == nil {
		t.Fatal("accepted network path")
	}
}
func TestCueChoiceAvoidsVocalOverlap(t *testing.T) {
	v := make([]float64, 900)
	for j := range v {
		v[j] = 1
	}
	x := analysis{bpm: 120, beats: []float64{2, 4, 6, 8, 10}, voice: v}
	y := analysis{bpm: 120, beats: []float64{0, 2, 4, 6, 8}, voice: append([]float64(nil), v...)}
	for j := 170; j < 280; j++ {
		y.voice[j] = 0
	}
	c, e := chooseCue(x, y, 12, 12)
	if e != nil || c.inSec != 4 || c.outSec != 10 || c.length != 2 || c.speed != 1 {
		t.Fatal(c, e)
	}
	y.bpm = 80
	c, _ = chooseCue(x, y, 12, 12)
	if c.speed != 1 || c.mode == "beat-aligned, vocal-aware" {
		t.Fatal(c)
	}
	r := renderTransition(generated(12*rate), generated(12*rate), c)
	if len(r.l) == 0 || rms(r) == 0 || math.IsNaN(rms(r)) {
		t.Fatal("invalid rendered preview")
	}
}
func TestMicrosoftArchiveAndModelInference(t *testing.T) {
	dir := os.Getenv("VYNERO_TEST_MODEL_DIR")
	if dir == "" {
		t.Skip("requires separately downloaded exact model fixtures; never downloads music")
	}
	if p := os.Getenv("VYNERO_TEST_RUNTIME_ARCHIVE"); p != "" {
		b, e := os.ReadFile(p)
		if e != nil {
			t.Fatal(e)
		}
		d := t.TempDir()
		if e = unpackRuntime(d, b); e != nil {
			t.Fatal(e)
		}
		for _, a := range rtFiles {
			if !verified(d, a) {
				t.Fatalf("runtime asset %s", a.file)
			}
		}
	}
	t.Setenv("VYNERO_MODEL_DIR", dir)
	for _, name := range []string{"automix", "karaoke"} {
		r, e := dispatch(context.Background(), []string{"test", name})
		if e != nil {
			t.Fatal(e)
		}
		if !r.OK {
			t.Fatal(r)
		}
		if name == "automix" && (r.Results["beatCount"].(int) < 8 || math.Abs(r.Results["bpm"].(float64)-120) > 3) {
			t.Fatal(r)
		}
		if name == "karaoke" && (r.Results["stems"] != 4 || r.Results["instrumentalRMS"].(float64) < .001) {
			t.Fatal(r)
		}
	}
}
