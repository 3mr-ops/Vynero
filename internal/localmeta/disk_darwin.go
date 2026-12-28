//go:build darwin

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
	return s.Flags&unix.MNT_LOCAL != 0
}
