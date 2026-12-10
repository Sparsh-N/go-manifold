package manifold

// This file holds the Go functions that C calls back into. cgo forbids C
// definitions in the preamble of a file that uses //export, so the C shims
// that pass these functions to manifoldc live in callback_shims.go.

/*
#include <manifold/manifoldc.h>
*/
import "C"

import (
	"runtime/cgo"
	"sync"
	"sync/atomic"
	"unsafe"
)

// callback is the Go state behind one C call that takes a callback. A
// cgo.Handle to it travels through manifoldc's void* context argument; Go
// pointers can't be passed that way, so the handle is an integer ID.
type callback struct {
	op string

	warp3 func(Vec3) Vec3
	warp2 func(Vec2) Vec2
	sdf   func(Vec3) float64
	props func(newProp []float64, pos Vec3, oldProp []float64)
	// nNew and nOld are the property counts for props.
	nNew, nOld int
	// obj collects text from the OBJ writers.
	obj []byte

	// The first panic is recorded and later calls become no-ops. A panic must
	// not unwind through C++ frames, so every exported function recovers.
	failed atomic.Bool
	mu     sync.Mutex
	err    error
}

func (cb *callback) recover() {
	if r := recover(); r != nil {
		cb.mu.Lock()
		if cb.err == nil {
			cb.err = &PanicError{Op: cb.op, Value: r}
		}
		cb.mu.Unlock()
		cb.failed.Store(true)
	}
}

// run calls f with a handle to cb and returns the callback's error, if any.
// The handle is deleted when f returns, which is safe because every
// manifoldc callback runs eagerly within the call (verified in the C source;
// none is stored for lazy evaluation).
func (cb *callback) run(f func(h C.uintptr_t)) error {
	h := cgo.NewHandle(cb)
	defer h.Delete()
	f(C.uintptr_t(h))
	cb.mu.Lock()
	defer cb.mu.Unlock()
	return cb.err
}

func callbackFrom(ctx unsafe.Pointer) *callback {
	return cgo.Handle(uintptr(ctx)).Value().(*callback)
}

//export goManifoldWarp3
func goManifoldWarp3(x, y, z C.double, ctx unsafe.Pointer) (out C.ManifoldVec3) {
	out = C.ManifoldVec3{x: x, y: y, z: z}
	cb := callbackFrom(ctx)
	if cb.failed.Load() {
		return out
	}
	defer cb.recover()
	v := cb.warp3(Vec3{float64(x), float64(y), float64(z)})
	return C.ManifoldVec3{x: C.double(v.X), y: C.double(v.Y), z: C.double(v.Z)}
}

//export goCrossSectionWarp
func goCrossSectionWarp(x, y C.double, ctx unsafe.Pointer) (out C.ManifoldVec2) {
	out = C.ManifoldVec2{x: x, y: y}
	cb := callbackFrom(ctx)
	if cb.failed.Load() {
		return out
	}
	defer cb.recover()
	v := cb.warp2(Vec2{float64(x), float64(y)})
	return C.ManifoldVec2{x: C.double(v.X), y: C.double(v.Y)}
}

//export goManifoldSdf
func goManifoldSdf(x, y, z C.double, ctx unsafe.Pointer) (out C.double) {
	cb := callbackFrom(ctx)
	if cb.failed.Load() {
		return 0
	}
	defer cb.recover()
	return C.double(cb.sdf(Vec3{float64(x), float64(y), float64(z)}))
}

//export goManifoldSetProps
func goManifoldSetProps(newProp *C.double, pos C.ManifoldVec3, oldProp *C.double, ctx unsafe.Pointer) {
	cb := callbackFrom(ctx)
	if cb.failed.Load() {
		return
	}
	defer cb.recover()
	// The slices alias C memory owned by Manifold and are valid only during
	// this call. double and float64 have the same layout.
	var np, op []float64
	if cb.nNew > 0 && newProp != nil {
		np = unsafe.Slice((*float64)(unsafe.Pointer(newProp)), cb.nNew)
	}
	if cb.nOld > 0 && oldProp != nil {
		op = unsafe.Slice((*float64)(unsafe.Pointer(oldProp)), cb.nOld)
	}
	cb.props(np, vec3FromC(pos), op)
}

//export goManifoldWriteOBJ
func goManifoldWriteOBJ(s *C.char, ctx unsafe.Pointer) {
	cb := callbackFrom(ctx)
	defer cb.recover()
	cb.obj = append(cb.obj, C.GoString(s)...)
}
