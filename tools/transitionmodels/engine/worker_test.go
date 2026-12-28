//go:build (windows || linux) && amd64

package engine

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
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
	r, e := dispatch(context.Background(), []string{"status"}, "")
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
		r, e := dispatch(context.Background(), []string{"test", name}, "")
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

func TestOneShotEntryReturnsJSONWithoutOpeningProfile(t *testing.T) {
	root := t.TempDir()
	t.Setenv("VYNERO_MODEL_DIR", filepath.Join(root, "does-not-exist"))
	for _, c := range []struct {
		args []string
		want int
	}{{[]string{"status"}, 0}, {[]string{"status", "unexpected"}, 1}, {[]string{"unknown"}, 1}} {
		var b bytes.Buffer
		if n := Run(c.args, &b, "synthetic notice"); n != c.want {
			t.Fatalf("exit %d, want %d", n, c.want)
		}
		var r response
		if err := json.Unmarshal(b.Bytes(), &r); err != nil || r.OK != (c.want == 0) || r.Action != c.args[0] || r.Auto || r.Karaoke {
			t.Fatalf("bad worker response %s err=%v", b.Bytes(), err)
		}
	}
	if ds, err := os.ReadDir(root); err != nil || len(ds) != 0 {
		t.Fatalf("empty status/test polluted disk: %v %v", ds, err)
	}
}
