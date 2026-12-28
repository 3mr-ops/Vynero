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
	exe, err := os.Executable()
	if err != nil {
		return modelReport{}, err
	}
	worker := filepath.Join(filepath.Dir(exe), "vynero-models.exe")
	args := []string{action}
	if pack != "" {
		args = append(args, pack)
	}
	if _, err := os.Stat(worker); err != nil {
		return modelReport{}, err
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
		return modelReport{}, err
	}
	if err = <-done; err != nil {
		return modelReport{}, fmt.Errorf("model worker failed: %w", err)
	}
	return parseModelReport(out.buffer.Bytes(), action, pack)
}
