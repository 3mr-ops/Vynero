//go:build windows && amd64

package main

import (
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"strings"
)

func isLocalDisk(p string) bool {
	if !validLocalPath(p) {
		return false
	}
	if _, e := os.Lstat(p); os.IsNotExist(e) {
		p = filepath.Dir(p)
	}
	real, e := filepath.EvalSymlinks(p)
	if e != nil || !validLocalPath(real) {
		return false
	}
	vol := filepath.VolumeName(real)
	if len(vol) != 2 || vol[1] != ':' || strings.Contains(real[2:], ":") {
		return false
	}
	s, e := windows.UTF16PtrFromString(vol + `\`)
	if e != nil {
		return false
	}
	t := windows.GetDriveType(s)
	return t == 2 || t == 3 || t == 6
}
