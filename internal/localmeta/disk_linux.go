//go:build linux

package localmeta

import (
	"golang.org/x/sys/unix"
	"path/filepath"
)

func localDisk(p string) bool {
	if !validLocalPath(p) {
		return false
	}
	real, e := filepath.EvalSymlinks(p)
	if e != nil || filepath.Clean(p) != real {
		return false
	}
	var s unix.Statfs_t
	if unix.Statfs(real, &s) != nil {
		return false
	}
	switch s.Type {
	case 0xEF53, 0x01021994, 0x58465342, 0x9123683E, 0x794c7630, 0x2fc12fc1, 0x4d44, 0x5346544e, 0x2011bab0:
		return true
	}
	return false
}
