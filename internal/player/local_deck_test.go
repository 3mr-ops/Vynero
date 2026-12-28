package player

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The loopback server can only return exact registered file handles to
// requests with its capability; traversal and origin-less commands fail.
func TestLocalDeckCapabilityAndRange(t *testing.T) {
	d, err := listenLocalDeck(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	path := filepath.Join(t.TempDir(), "authorized.wav")
	b := []byte("RIFFxxxxWAVEtest generated fixture")
	if err := os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = d.RegisterFile(1, f); err != nil {
		f.Close()
		t.Fatal(err)
	}
	prefix := "http://" + d.addr + "/" + d.key + "/"
	get := func(url string, headers map[string]string) (int, string) {
		req, _ := http.NewRequest("GET", url, nil)
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		r, e := http.DefaultClient.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		defer r.Body.Close()
		s, _ := io.ReadAll(r.Body)
		return r.StatusCode, string(s)
	}
	if code, body := get(prefix+"audio/1", map[string]string{"Range": "bytes=0-3"}); code != 206 || body != "RIFF" {
		t.Fatalf("authorized range %d %q", code, body)
	}
	for _, url := range []string{"http://" + d.addr + "/wrong/audio/1", prefix + "audio/999", prefix + "audio/../authorized.wav"} {
		if code, _ := get(url, nil); code != 404 {
			t.Fatalf("unregistered path served: %d", code)
		}
	}
	r, e := http.Post(prefix+"event", "application/json", strings.NewReader(`{"kind":"ready"}`))
	if e != nil {
		t.Fatal(e)
	}
	r.Body.Close()
	if r.StatusCode != 403 {
		t.Fatalf("untrusted event accepted: %d", r.StatusCode)
	}
	d.Remove(1)
	if code, _ := get(prefix+"audio/1", nil); code != 404 {
		t.Fatal("removed file served")
	}
}
