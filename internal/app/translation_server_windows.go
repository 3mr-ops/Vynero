package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"golang.org/x/sys/windows"

	"vinyl/internal/player"
)

const bundledTranslationSupported = true

func runBundledTranslation(ctx context.Context, _ fs.FS, status func(string, bool)) {
	exe, err := os.Executable()
	if err != nil {
		status("Offline translation could not start.", false)
		return
	}
	data, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		status("Offline translation could not start.", false)
		return
	}
	name := windows.StringToUTF16Ptr("Local\\SpotVerse-Bundled-Translation-" + player.BundledTranslationPort)
	lock, err := windows.CreateMutex(nil, false, name)
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		if lock != 0 {
			windows.CloseHandle(lock)
		}
		status("Offline translation is already starting in another Vynero instance.", false)
		return
	}
	if err != nil {
		status("Offline translation could not start.", false)
		return
	}
	defer windows.CloseHandle(lock)
	portInUse := func() bool {
		dialer := net.Dialer{Timeout: 180 * time.Millisecond}
		conn, err := dialer.DialContext(ctx, "tcp", "127.0.0.1:"+player.BundledTranslationPort)
		if err != nil {
			return false
		}
		conn.Close()
		return true
	}
	if portInUse() {
		status("Offline translation port is already in use. No new worker was started.", false)
		return
	}
	if ctx.Err() != nil {
		return
	}
	dir := translationRuntime(exe, data)
	if dir == "" {
		status(translationSetupRequired, false)
		return
	}
	if err := os.MkdirAll(data, 0700); err != nil {
		log.Printf("translation profile: %v", err)
		status("Offline translation could not start.", false)
		return
	}
	output, err := os.Create(filepath.Join(data, "translation.log"))
	if err != nil {
		log.Printf("translation server: %v", err)
		status("Offline translation could not start.", false)
		return
	}
	defer output.Close()
	if ctx.Err() != nil {
		return
	}
	if portInUse() {
		status("Offline translation port is already in use. No new worker was started.", false)
		return
	}
	status("Starting offline lyrics translation.", false)
	cmd := exec.Command(filepath.Join(dir, "python", "python.exe"), "-u", filepath.Join(dir, "serve.py"), player.BundledTranslationPort, data)
	cmd.Dir = dir
	cmd.Stdout, cmd.Stderr = output, output
	workerCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	done, err := startTranslationJob(workerCtx, cmd)
	if err != nil {
		if ctx.Err() == nil {
			log.Printf("translation server: %v", err)
			status("Offline translation could not start. Details are in translation.log.", false)
		}
		return
	}
	client := translationReadinessClient()
	defer client.CloseIdleConnections()
	err = waitTranslationWorker(ctx, done, cancel, 3*time.Minute, 400*time.Millisecond, func(ctx context.Context) bool {
		return probeTranslationLanguages(ctx, client, player.BundledTranslationURL)
	}, func() { status("", true) })
	if ctx.Err() == nil {
		log.Printf("translation server: %v", err)
		if errors.Is(err, errTranslationStartupTimeout) {
			status(translationStartupTimeout, false)
		} else {
			status("Offline translation could not start. Details are in translation.log.", false)
		}
	}
}

func translationReadinessClient() *http.Client {
	return &http.Client{
		Timeout:       time.Second,
		Transport:     &http.Transport{Proxy: nil},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func probeTranslationLanguages(ctx context.Context, client *http.Client, endpoint string) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"/languages", nil)
	if err != nil {
		return false
	}
	response, err := client.Do(req)
	if err != nil {
		return false
	}
	defer response.Body.Close()
	var languages []struct{ Code string }
	if response.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&languages) != nil || len(languages) == 0 {
		return false
	}
	for _, language := range languages {
		if language.Code == "en" {
			return true
		}
	}
	return false
}

// Only the explicit Settings download invokes this installer. Existing
// complete runtimes are reused; the caller owns the finite setup deadline.
func prepareBundledTranslation(ctx context.Context, assets fs.FS) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	data, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return err
	}
	if translationRuntime(exe, data) != "" {
		return nil
	}
	if err := os.MkdirAll(data, 0700); err != nil {
		return err
	}
	output, err := os.Create(filepath.Join(data, "translation.log"))
	if err != nil {
		return err
	}
	defer output.Close()
	dir, err := installTranslation(ctx, assets, output)
	if err != nil {
		log.Printf("translation setup: %v", err)
		return err
	}
	if !completeBundledRuntime(dir) {
		return errors.New("offline setup did not produce a complete runtime")
	}
	return nil
}

func installTranslation(ctx context.Context, assets fs.FS, output *os.File) (string, error) {
	if assets == nil {
		return "", fmt.Errorf("offline translation assets are unavailable")
	}
	local := os.Getenv("LOCALAPPDATA")
	if !filepath.IsAbs(local) {
		return "", fmt.Errorf("LOCALAPPDATA is unavailable")
	}
	dir := filepath.Join(local, "SpotVerse", "LibreTranslate")
	stage, err := os.MkdirTemp("", "vynero-setup-")
	if err != nil {
		return "", err
	}
	for _, name := range []string{"install-vynero-translation.ps1", "serve-translation.py"} {
		body, err := fs.ReadFile(assets, "scripts/"+name)
		if err != nil {
			_ = os.RemoveAll(stage)
			return "", err
		}
		if err = os.WriteFile(filepath.Join(stage, name), body, 0600); err != nil {
			_ = os.RemoveAll(stage)
			return "", err
		}
	}
	defer os.RemoveAll(stage)
	powershell := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	cmd := exec.Command(powershell, "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", filepath.Join(stage, "install-vynero-translation.ps1"), "-InstallDirectory", dir)
	cmd.Stdout, cmd.Stderr = output, output
	done, err := startTranslationJob(ctx, cmd)
	if err != nil {
		return "", err
	}
	if err := <-done; err != nil {
		return "", err
	}
	return dir, nil
}
func translationRuntime(exe, profile string) string {
	candidates := []string{filepath.Join(filepath.Dir(exe), "LibreTranslate")}
	if saved, err := os.ReadFile(filepath.Join(profile, "translation-runtime.txt")); err == nil {
		path := strings.TrimSpace(strings.TrimPrefix(string(saved), "\uFEFF"))
		if filepath.IsAbs(path) {
			candidates = append(candidates, path)
		}
	}
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		candidates = append(candidates, filepath.Join(local, "SpotVerse", "LibreTranslate"))
	}
	for _, path := range candidates {
		if completeBundledRuntime(path) {
			return path
		}
	}
	return ""
}

func completeBundledRuntime(dir string) bool {
	if dir == "" {
		return false
	}
	files := []string{"serve.py", filepath.Join("python", "python.exe")}
	for _, pair := range []string{"en_ar", "ar_en", "de_en", "es_en"} {
		files = append(files, filepath.Join("models", pair, "model", "model.bin"),
			filepath.Join("models", pair, "minisbd", strings.Split(pair, "_")[0]+".onnx"))
	}
	for _, name := range files {
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			return false
		}
	}
	return true
}
