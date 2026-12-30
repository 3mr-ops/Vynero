package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTranslationIncompleteRuntimeIsNotReady(t *testing.T) {
	root := t.TempDir()
	write := func(name string) {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte{1}, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("serve.py")
	write(filepath.Join("python", "python.exe"))
	if completeBundledRuntime(root) {
		t.Fatal("missing models were marked ready")
	}
	for _, pair := range []string{"en_ar", "ar_en", "de_en", "es_en"} {
		write(filepath.Join("models", pair, "model", "model.bin"))
		write(filepath.Join("models", pair, "minisbd", strings.Split(pair, "_")[0]+".onnx"))
	}
	if !completeBundledRuntime(root) {
		t.Fatal("complete fixture unrecognized")
	}
}

func TestTranslationReadinessProbeRejectsRedirectAndHTML(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("readiness probe must not follow redirects")
	}))
	defer target.Close()
	client := translationReadinessClient()
	defer client.CloseIdleConnections()
	for _, tc := range []struct {
		name, body     string
		redirect, want bool
	}{
		{"redirect", "", true, false}, {"html", "<html>ok</html>", false, false},
		{"missing language", "[{\"code\":\"ar\"}]", false, false}, {"ready", "[{\"code\":\"en\"},{\"code\":\"ar\"}]", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/languages" {
					t.Errorf("wrong endpoint %q", r.URL.Path)
				}
				if tc.redirect {
					http.Redirect(w, r, target.URL, http.StatusFound)
					return
				}
				w.Write([]byte(tc.body))
			}))
			defer s.Close()
			if got := probeTranslationLanguages(context.Background(), client, s.URL); got != tc.want {
				t.Fatalf("probe %t, want %t", got, tc.want)
			}
		})
	}
}
