//go:build (windows || linux) && amd64

// The optional model worker is independent of playback and never contacts a media service.
package engine

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const src = "https://github.com/TeamBitChord/BitChord/releases/download/v1.12/"

type asset struct {
	file string
	size int64
	hash string
	url  string
}

var beat = asset{"model_beat_this_final0_q8.onnx", 23138816, "7801f9c1adfd5ff193f37ececa3320bf1fda1ddee2bf7de341cea4c25ffd0acd", src + "model_beat_this_final0_q8.onnx"}
var voice = asset{"model_vocals_umxhq_int8.onnx", 9054206, "a2be987b55a29bc149d3a6ae99b08175d81f85ee292a8ea21f96c3a473bc94cb", src + "model_vocals_umxhq_int8.onnx"}
var stems = asset{"model_stems_scnet_q8.onnx", 26844182, "2b7ea1b451dc18a4c51d25ffbd4e4b3d4570bd9a1798425ba421f05b29abede5", src + "model_stems_scnet_q8.onnx"}
var wheel = asset{"microsoft-runtime-archive", 13468349, "902c756d8b633ce0dedd889b7c08459433fbcf35e9c38d1c03ddc020f0648c6e", "https://files.pythonhosted.org/packages/3a/db/1b4a62e23183a0c3fe441782462c0ede9a2a65c6bbffb9582fab7c7a0d38/onnxruntime-1.23.2-cp311-cp311-win_amd64.whl"}

// The .whl is just a ZIP from Microsoft's official PyPI release; only the stand-alone
// native CPU DLL and its license documents are used, not Python.
var rtFiles = []asset{
	{"onnxruntime.dll", 15710280, "93457c4f17904d0ab98f3e9ac27ed153993f4b5b769337cbfd6f4c528fb0a509", "onnxruntime/capi/onnxruntime.dll"},
	{"onnxruntime_providers_shared.dll", 22088, "056da4c9eec7a635ff79b8209b52ad1f6930528780257733955db3cdbcb59358", "onnxruntime/capi/onnxruntime_providers_shared.dll"},
	{"ORT-LICENSE.txt", 1094, "c250d6278f0b47a6439fb7592b08b58a55eb9f535aa49a1db63211c3f982b674", "onnxruntime/LICENSE"},
	{"ORT-ThirdPartyNotices.txt", 333022, "e00f828e0a33de591a355ae6606d2625f5758da7d2c844db7821c9dd3e3647b6", "onnxruntime/ThirdPartyNotices.txt"},
	{"ORT-Privacy.md", 2490, "bfb7712b075f3f07e3ebee5dc2a296d1de32dbf71ad28663f73d1538cb6c3b08", "onnxruntime/Privacy.md"},
}
var linuxTestRuntime = asset{"libonnxruntime.so.1.23.2", 22326072, "718c3fb0785d5ea06061b92c32ce4ad35be1bd4c71ae6192efe06f1ab21f0f8a", ""}

func baseDir() (string, error) {
	if s := os.Getenv("VYNERO_MODEL_DIR"); s != "" {
		if !filepath.IsAbs(s) {
			return "", errors.New("model directory must be absolute")
		}
		return filepath.Clean(s), nil
	}
	d, e := os.UserCacheDir()
	return filepath.Join(d, "Vynero", "ModelPacks", "v1"), e
}
func verifyData(a asset, b []byte) error {
	if int64(len(b)) != a.size {
		return fmt.Errorf("%s is incomplete", a.file)
	}
	h := sha256.Sum256(b)
	if hex.EncodeToString(h[:]) != a.hash {
		return fmt.Errorf("%s checksum mismatch", a.file)
	}
	return nil
}
func readAsset(dir string, a asset) ([]byte, error) {
	p := filepath.Join(dir, a.file)
	info, e := os.Lstat(p)
	if e != nil {
		return nil, e
	}
	if !info.Mode().IsRegular() || info.Size() != a.size {
		return nil, fmt.Errorf("invalid %s", a.file)
	}
	f, e := os.Open(p)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, a.size+1))
	if e == nil {
		e = verifyData(a, b)
	}
	return b, e
}
func verified(dir string, a asset) bool {
	p := filepath.Join(dir, a.file)
	info, e := os.Lstat(p)
	if e != nil || !info.Mode().IsRegular() || info.Size() != a.size {
		return false
	}
	f, e := os.Open(p)
	if e != nil {
		return false
	}
	defer f.Close()
	h := sha256.New()
	n, e := io.Copy(h, io.LimitReader(f, a.size+1))
	return e == nil && n == a.size && hex.EncodeToString(h.Sum(nil)) == a.hash
}
func pack(name string) ([]asset, error) {
	switch name {
	case "automix":
		return []asset{beat, voice}, nil
	case "karaoke":
		return []asset{stems}, nil
	}
	return nil, errors.New("unknown model pack")
}
func runtimeReady(dir string) bool {
	if runtime.GOOS == "linux" {
		return verified(dir, linuxTestRuntime)
	}
	for _, a := range rtFiles {
		if !verified(dir, a) {
			return false
		}
	}
	return true
}
func ready(dir, name string) bool {
	m, e := pack(name)
	if e != nil {
		return false
	}
	for _, a := range m {
		if !verified(dir, a) {
			return false
		}
	}
	return true
}
func storeFile(dir string, a asset, source io.Reader) error {
	tmp, e := os.CreateTemp(dir, ".incomplete-")
	if e != nil {
		return e
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	h := sha256.New()
	n, e := io.Copy(io.MultiWriter(tmp, h), io.LimitReader(source, a.size+1))
	if e != nil {
		return e
	}
	if n != a.size || hex.EncodeToString(h.Sum(nil)) != a.hash {
		return fmt.Errorf("%s failed size or SHA-256 verification; current file unchanged", a.file)
	}
	if e = tmp.Sync(); e != nil {
		return e
	}
	if e = tmp.Close(); e != nil {
		return e
	}
	return os.Rename(tmp.Name(), filepath.Join(dir, a.file))
}

var client = &http.Client{Timeout: 4 * time.Minute, CheckRedirect: func(r *http.Request, via []*http.Request) error {
	h := r.URL.Hostname()
	if r.URL.Scheme != "https" || r.URL.User != nil || len(via) > 4 || !(h == "github.com" || h == "release-assets.githubusercontent.com" || h == "objects.githubusercontent.com" || h == "files.pythonhosted.org") {
		return errors.New("unapproved download redirect")
	}
	return nil
}}

func fetch(ctx context.Context, dir string, a asset) error {
	if verified(dir, a) {
		return nil
	}
	req, e := http.NewRequestWithContext(ctx, "GET", a.url, nil)
	if e != nil {
		return e
	}
	resp, e := client.Do(req)
	if e != nil {
		return e
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("download %s: HTTP %d", a.file, resp.StatusCode)
	}
	return storeFile(dir, a, resp.Body)
}
func unpackRuntime(dir string, b []byte) error {
	if e := verifyData(wheel, b); e != nil {
		return e
	}
	z, e := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if e != nil {
		return e
	}
	for _, a := range rtFiles {
		if verified(dir, a) {
			continue
		}
		r, e := z.Open(a.url)
		if e != nil {
			return e
		}
		e = storeFile(dir, a, r)
		r.Close()
		if e != nil {
			return e
		}
	}
	return nil
}
func install(ctx context.Context, dir, name, notices string) error {
	m, e := pack(name)
	if e != nil {
		return e
	}
	if e = os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	if e = storeNotices(dir, notices); e != nil {
		return e
	}
	if !runtimeReady(dir) {
		if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
			return errors.New("automatic runtime install is for Windows x64 only")
		}
		if e = fetch(ctx, dir, wheel); e != nil {
			return e
		}
		b, e := readAsset(dir, wheel)
		if e != nil {
			return e
		}
		if e = unpackRuntime(dir, b); e != nil {
			return e
		}
		os.Remove(filepath.Join(dir, wheel.file))
	}
	for _, a := range m {
		if e = fetch(ctx, dir, a); e != nil {
			return e
		}
	}
	return nil
}
func validLocalPath(s string) bool {
	return s != "" && !strings.Contains(s, "://") && !strings.HasPrefix(s, "//") && !strings.HasPrefix(s, `\\`) && filepath.IsAbs(s)
}
