package app

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Keep the local worker's tiny structured output bounded even on failure.
type modelOutput struct{ buffer bytes.Buffer }

func (b *modelOutput) Write(p []byte) (int, error) {
	n := len(p)
	if remaining := 65536 - b.buffer.Len(); remaining > 0 {
		b.buffer.Write(p[:min(remaining, n)])
	}
	return n, nil
}

func invokeModelPack(ctx context.Context, action, pack string) (modelReport, error) {
	args := []string{action}
	if pack != "" {
		args = append(args, pack)
	}
	data, err := invokeModelWorker(ctx, args...)
	if err != nil {
		return modelReport{}, err
	}
	return parseModelReport(data, action, pack)
}

func invokeModelWorker(ctx context.Context, args ...string) ([]byte, error) {

	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	worker := filepath.Join(filepath.Dir(exe), "vynero-models.exe")
	if _, err := os.Stat(worker); err != nil {
		return nil, err
	}
	cmd := exec.Command(worker, args...)
	// The private/reused app profile redirects LOCALAPPDATA, but large,
	// verified model packs are shared with the normal Vynero cache. Respect
	// an explicit model directory (e.g. isolated offline smoke testing).
	if os.Getenv("VYNERO_MODEL_DIR") == "" {
		local := filepath.Clean(os.Getenv("LOCALAPPDATA"))
		if filepath.IsAbs(local) && strings.EqualFold(filepath.Base(local), "SpotVersePreview") {
			cmd.Env = append(os.Environ(), "VYNERO_MODEL_DIR="+filepath.Join(filepath.Dir(local), "Vynero", "ModelPacks", "v1"))
		}
	}

	cmd.Dir = filepath.Dir(worker)
	var out modelOutput
	cmd.Stdout = &out
	// Borrow the existing private child process job: handles cancellation and
	// app exit, hides the console, and owns no unrelated Windows process.
	done, err := startTranslationJob(ctx, cmd)
	if err != nil {
		return nil, err
	}
	if err = <-done; err != nil {
		return out.buffer.Bytes(), fmt.Errorf("model worker failed: %w", err)
	}
	return out.buffer.Bytes(), nil
}
