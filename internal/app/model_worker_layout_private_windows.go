//go:build windows && (!amd64 || !vynero_signed_release)

package app

import "path/filepath"

func modelWorkerCommand(exe string, args []string) (string, []string) {
	return filepath.Join(filepath.Dir(exe), "vynero-models.exe"), args
}
