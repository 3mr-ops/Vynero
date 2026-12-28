//go:build linux && amd64

package engine

import "github.com/ebitengine/purego"

func openORT(p string) (uintptr, func(), error) {
	h, e := purego.Dlopen(p, purego.RTLD_NOW|purego.RTLD_LOCAL)
	if e != nil {
		return 0, nil, e
	}
	close := func() { _ = purego.Dlclose(h) }
	sym, e := purego.Dlsym(h, "OrtGetApiBase")
	if e != nil {
		close()
		return 0, nil, e
	}
	return sym, close, nil
}
