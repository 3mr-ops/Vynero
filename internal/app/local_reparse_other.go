//go:build !windows

package app

import "os"

func localReparse(info os.FileInfo) bool { return info.Mode()&os.ModeSymlink != 0 }
