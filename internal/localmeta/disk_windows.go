//go:build windows

package localmeta

import (
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"strings"
)

func localDisk(p string) bool {
	if !validLocalPath(p) {
		return false
	}
	real, e := filepath.EvalSymlinks(p)
	if e != nil || !strings.EqualFold(filepath.Clean(p), filepath.Clean(real)) {
		return false
	}
	vol := filepath.VolumeName(real)
	if len(vol) != 2 || vol[1] != ':' || strings.Contains(real[2:], ":") {
		return false
	}
	w, e := windows.UTF16PtrFromString(p)
	if e != nil {
		return false
	}
	a, e := windows.GetFileAttributes(w)
	if e != nil || a&(windows.FILE_ATTRIBUTE_REPARSE_POINT|windows.FILE_ATTRIBUTE_OFFLINE|windows.FILE_ATTRIBUTE_RECALL_ON_OPEN|windows.FILE_ATTRIBUTE_RECALL_ON_DATA_ACCESS) != 0 {
		return false
	}
	root, e := windows.UTF16PtrFromString(vol + `\`)
	if e != nil {
		return false
	}
	d := windows.GetDriveType(root)
	if d != 2 && d != 3 && d != 6 {
		return false
	}
	_, e = os.Lstat(real)
	return e == nil
}
