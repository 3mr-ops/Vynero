//go:build windows

package app

import (
	"os"
	"syscall"
)

func localReparse(info os.FileInfo) bool {
	s, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return info.Mode()&os.ModeSymlink != 0 || ok && s.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0
}
