//go:build (windows || linux) && amd64

package engine

import (
	"errors"
	"fmt"
	"github.com/ebitengine/purego"
	"math"
	"path/filepath"
	"runtime"
	"unsafe"
)

// Pinned Microsoft onnxruntime_c_api.h v1.23.2. Numeric slots are offsetof(OrtApi,
// field)/sizeof(void*). Test against actual ORT; never call an unknown ABI version.
type api struct {
	errText                                                    func(uintptr) string
	env                                                        func(int32, string, *uintptr) uintptr
	off                                                        func(uintptr) uintptr
	newSession                                                 func(uintptr, *byte, uintptr, uintptr, *uintptr) uintptr
	run                                                        func(uintptr, uintptr, []*byte, []uintptr, uintptr, []*byte, uintptr, []uintptr) uintptr
	opt                                                        func(*uintptr) uintptr
	noArena, noPattern                                         func(uintptr) uintptr
	intra, inter                                               func(uintptr, int32) uintptr
	tensor                                                     func(uintptr, *float32, uintptr, []int64, uintptr, int32, *uintptr) uintptr
	mem                                                        func(int32, int32, *uintptr) uintptr
	freeEnv, freeErr, freeMem, freeSession, freeValue, freeOpt func(uintptr)
}

func native(dir string) (*api, func(), error) {
	a := rtFiles[0]
	if runtime.GOOS == "linux" {
		a = linuxTestRuntime
	}
	if !runtimeReady(dir) {
		return nil, nil, errors.New("runtime missing or damaged; install the pack again")
	}
	p, done, e := openORT(filepath.Join(dir, a.file))
	if e != nil {
		return nil, nil, e
	}
	var base func() unsafe.Pointer
	purego.RegisterFunc(&base, p)
	baseAddr := base()
	if baseAddr == nil {
		done()
		return nil, nil, errors.New("ORT base unavailable")
	}
	var get func(uint32) unsafe.Pointer
	purego.RegisterFunc(&get, *(*uintptr)(baseAddr))
	tbl := get(23)
	if tbl == nil {
		done()
		return nil, nil, errors.New("ONNX Runtime ABI v23 unavailable")
	}
	bind := func(i uintptr, dst any) {
		purego.RegisterFunc(dst, *(*uintptr)(unsafe.Add(tbl, i*unsafe.Sizeof(uintptr(0)))))
	}
	t := new(api)
	bind(2, &t.errText)
	bind(3, &t.env)
	bind(6, &t.off)
	bind(8, &t.newSession)
	bind(9, &t.run)
	bind(10, &t.opt)
	bind(17, &t.noPattern)
	bind(19, &t.noArena)
	bind(24, &t.intra)
	bind(25, &t.inter)
	bind(49, &t.tensor)
	bind(69, &t.mem)
	bind(92, &t.freeEnv)
	bind(93, &t.freeErr)
	bind(94, &t.freeMem)
	bind(95, &t.freeSession)
	bind(96, &t.freeValue)
	bind(100, &t.freeOpt)
	return t, done, nil
}
func (t *api) ck(code uintptr) error {
	if code == 0 {
		return nil
	}
	msg := t.errText(code)
	t.freeErr(code)
	return fmt.Errorf("ONNX: %s", msg)
}

type field struct {
	name  string
	shape []int64
	data  []float32
}

func slots(dims []int64) (int, error) {
	n := int64(1)
	for _, v := range dims {
		if v <= 0 || v > 20000000 || n > 20000000/v {
			return 0, errors.New("tensor dimensions outside contract")
		}
		n *= v
	}
	return int(n), nil
}
func (t *api) eval(dir string, a asset, input field, outputs []field) error {
	blob, e := readAsset(dir, a)
	if e != nil {
		return e
	}
	var env, opt, sess, mem uintptr
	if e = t.ck(t.env(3, "VyneroModels", &env)); e != nil {
		return e
	}
	defer t.freeEnv(env)
	if e = t.ck(t.off(env)); e != nil {
		return e
	}
	if e = t.ck(t.opt(&opt)); e != nil {
		return e
	}
	defer t.freeOpt(opt)
	for _, f := range []func() uintptr{func() uintptr { return t.noArena(opt) }, func() uintptr { return t.noPattern(opt) }, func() uintptr { return t.intra(opt, 2) }, func() uintptr { return t.inter(opt, 1) }} {
		if e = t.ck(f()); e != nil {
			return e
		}
	}
	var pin runtime.Pinner
	pin.Pin(&blob[0])
	defer pin.Unpin()
	if e = t.ck(t.newSession(env, &blob[0], uintptr(len(blob)), opt, &sess)); e != nil {
		return e
	}
	defer t.freeSession(sess)
	if e = t.ck(t.mem(1, 0, &mem)); e != nil {
		return e
	}
	defer t.freeMem(mem)
	makeTensor := func(f field) (uintptr, error) {
		n, e := slots(f.shape)
		if e != nil || n != len(f.data) {
			return 0, errors.New("bad tensor buffer shape")
		}
		pin.Pin(&f.data[0])
		var v uintptr
		e = t.ck(t.tensor(mem, &f.data[0], uintptr(n)*4, f.shape, uintptr(len(f.shape)), 1, &v))
		return v, e
	}
	name := func(s string) *byte { b := append([]byte(s), 0); pin.Pin(&b[0]); return &b[0] }
	iv, e := makeTensor(input)
	if e != nil {
		return e
	}
	defer t.freeValue(iv)
	names := make([]*byte, len(outputs))
	values := make([]uintptr, len(outputs))
	for i, o := range outputs {
		names[i] = name(o.name)
		values[i], e = makeTensor(o)
		if e != nil {
			return e
		}
		defer t.freeValue(values[i])
	}
	if e = t.ck(t.run(sess, 0, []*byte{name(input.name)}, []uintptr{iv}, 1, names, uintptr(len(names)), values)); e != nil {
		return e
	}
	for _, o := range outputs {
		for _, v := range o.data {
			if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
				return errors.New("model produced nonfinite values")
			}
		}
	}
	return nil
}
