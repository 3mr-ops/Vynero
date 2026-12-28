//go:build linux && amd64

package engine

import (
	"golang.org/x/sys/unix"
	"os"
	"path/filepath"
)

func isLocalDisk(p string) bool {
	if !validLocalPath(p) {
		return false
	}
	if _, e := os.Lstat(p); os.IsNotExist(e) {
		p = filepath.Dir(p)
	}
	var s unix.Statfs_t
	if unix.Statfs(p, &s) != nil {
		return false
	}
	switch s.Type {
	case 0xEF53, 0x01021994, 0x58465342, 0x9123683E, 0x794c7630, 0x2fc12fc1:
		return true
	}
	return false
}

func localAudioAttributes(string) bool { return true }
