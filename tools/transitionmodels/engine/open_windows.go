//go:build windows && amd64

package engine

import (
	"fmt"
	"golang.org/x/sys/windows"
)

func openORT(p string) (uintptr, func(), error) {
	h, e := windows.LoadLibraryEx(p, 0, windows.LOAD_LIBRARY_SEARCH_SYSTEM32)
	if e != nil {
		return 0, nil, fmt.Errorf("could not load the verified CPU runtime; Windows may need the Microsoft Visual C++ 2015–2022 x64 Redistributable: %w", e)
	}
	close := func() { _ = windows.FreeLibrary(h) }
	sym, e := windows.GetProcAddress(h, "OrtGetApiBase")
	if e != nil {
		close()
		return 0, nil, e
	}
	return sym, close, nil
}
