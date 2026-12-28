//go:build !windows

package app

import (
	"fmt"
	"path/filepath"
)

func localPreviewDisk(path string) bool { return filepath.IsAbs(path) }
func playLocalPreviewWAV(data []byte, volume float64) (func(), error) {
	return nil, fmt.Errorf("preview available on Windows")
}
