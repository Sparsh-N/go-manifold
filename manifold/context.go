package manifold

/*
#include <manifold/manifoldc.h>
*/
import "C"

import (
	"context"
	"fmt"
	"runtime"
	"sync"
	"unsafe"
)

// ExecutionContext observes and cancels long-running Manifold evaluations
// (manifoldc's ManifoldExecutionContext). It is an owned handle like
// Manifold: Close it when done.
//
// Cancel, Cancelled and Progress are safe to call from any goroutine while an
// evaluation runs. Cancellation is sticky: once cancelled, every later
// evaluation through this context returns Cancelled, so use a fresh context
// per evaluation. Most callers want Manifold.StatusContext, which manages
// one for you.
type ExecutionContext struct {
	ptr     *C.ManifoldExecutionContext
	cleanup runtime.Cleanup
}

func freeExecutionContext(p *C.ManifoldExecutionContext) {
	C.manifold_delete_execution_context(p)
	liveHandles.Add(-1)
}

// NewExecutionContext returns a new, uncancelled context.
func NewExecutionContext() *ExecutionContext {
	p := C.manifold_execution_context(unsafe.Pointer(C.manifold_alloc_execution_context()))
	liveHandles.Add(1)
	ec := &ExecutionContext{ptr: p}
	ec.cleanup = runtime.AddCleanup(ec, freeExecutionContext, p)
	return ec
}

// Close frees the context. It is idempotent and safe on a nil receiver. It
// must not run concurrently with other methods on the same context.
func (ec *ExecutionContext) Close() error {
	if ec == nil || ec.ptr == nil {
		return nil
	}
	ec.cleanup.Stop()
	freeExecutionContext(ec.ptr)
	ec.ptr = nil
	return nil
}

func (ec *ExecutionContext) closed() bool { return ec == nil || ec.ptr == nil }

// Cancel requests cancellation. It is idempotent.
func (ec *ExecutionContext) Cancel() error {
	if ec.closed() {
		return ErrClosed
	}
	C.manifold_execution_context_cancel(ec.ptr)
	runtime.KeepAlive(ec)
	return nil
}

// Cancelled reports whether cancellation has been requested.
func (ec *ExecutionContext) Cancelled() (bool, error) {
	if ec.closed() {
		return false, ErrClosed
	}
	c := C.manifold_execution_context_cancelled(ec.ptr) != 0
	runtime.KeepAlive(ec)
	return c, nil
}

// Progress returns the progress of the current evaluation in [0, 1]. It is 1
// when no work is pending.
func (ec *ExecutionContext) Progress() (float64, error) {
	if ec.closed() {
		return 0, ErrClosed
	}
	p := float64(C.manifold_execution_context_progress(ec.ptr))
	runtime.KeepAlive(ec)
	return p, nil
}

// WithContext returns a copy of m with ec attached. The attachment is used by
// the next eager operation on the result: Status, Refine*, Hull,
// MinkowskiSum or MinkowskiDifference. Lazy operations (transforms, Booleans)
// drop it.
func (m *Manifold) WithContext(ec *ExecutionContext) (*Manifold, error) {
	if ec.closed() {
		return nil, ErrClosed
	}
	r, err := m.derive(func(mem unsafe.Pointer, p *C.ManifoldManifold) *C.ManifoldManifold {
		return C.manifold_with_context(mem, p, ec.ptr)
	})
	runtime.KeepAlive(ec)
	return r, err
}

// StatusContext is Status, but cancellable: if ctx is done before evaluation
// finishes, Manifold stops at its next check (between sub-Booleans; a single
// huge Boolean runs to completion) and the error matches both Cancelled and
// ctx's cause under errors.Is.
//
// Cancellation is permanent for the evaluated tree: Manifold records the
// Cancelled status in the shared CSG nodes, so m itself (and any handle
// sharing them) reports Cancelled afterwards. Rebuild from the inputs to
// retry, and never cache a cancelled result.
func (m *Manifold) StatusContext(ctx context.Context) error {
	if m.closed() {
		return ErrClosed
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("%w (%w)", Cancelled, context.Cause(ctx))
	}
	ec := NewExecutionContext()
	defer ec.Close()
	w, err := m.WithContext(ec)
	if err != nil {
		return err
	}
	defer w.Close()

	// AfterFunc runs cancel in its own goroutine. stop() cannot wait for a
	// cancel that has already started, so the mutex and done flag make sure
	// no cancel touches ec after it is closed (the deferred Close above).
	var mu sync.Mutex
	done := false
	stop := context.AfterFunc(ctx, func() {
		mu.Lock()
		defer mu.Unlock()
		if !done {
			ec.Cancel()
		}
	})
	err = w.Status()
	stop()
	mu.Lock()
	done = true
	mu.Unlock()

	if err == Cancelled && ctx.Err() != nil {
		return fmt.Errorf("%w (%w)", Cancelled, context.Cause(ctx))
	}
	return err
}

// LevelSet is the cancellable, progress-reporting variant of the package
// LevelSet function.
func (ec *ExecutionContext) LevelSet(sdf func(Vec3) float64, bounds Box, edgeLength, level, tolerance float64) (*Manifold, error) {
	return levelSet(ec, sdf, bounds, edgeLength, level, tolerance, false)
}

// LevelSetSeq is the cancellable variant of LevelSetSeq.
func (ec *ExecutionContext) LevelSetSeq(sdf func(Vec3) float64, bounds Box, edgeLength, level, tolerance float64) (*Manifold, error) {
	return levelSet(ec, sdf, bounds, edgeLength, level, tolerance, true)
}

// OfMeshGL is the cancellable variant of the package OfMeshGL function.
func (ec *ExecutionContext) OfMeshGL(mesh *MeshGL) (*Manifold, error) {
	if ec.closed() {
		return nil, ErrClosed
	}
	gl, err := mesh.toC("ExecutionContext.OfMeshGL")
	if err != nil {
		return nil, err
	}
	defer C.manifold_delete_meshgl(gl)
	p := C.manifold_execution_context_of_meshgl(newMem(), ec.ptr, gl)
	runtime.KeepAlive(ec)
	return checked(p)
}

// OfMeshGL64 is the cancellable variant of OfMeshGL64.
func (ec *ExecutionContext) OfMeshGL64(mesh *MeshGL64) (*Manifold, error) {
	if ec.closed() {
		return nil, ErrClosed
	}
	gl, err := mesh.toC("ExecutionContext.OfMeshGL64")
	if err != nil {
		return nil, err
	}
	defer C.manifold_delete_meshgl64(gl)
	p := C.manifold_execution_context_of_meshgl64(newMem(), ec.ptr, gl)
	runtime.KeepAlive(ec)
	return checked(p)
}

// Smooth is the cancellable variant of the package Smooth function.
func (ec *ExecutionContext) Smooth(mesh *MeshGL, sharpened []Smoothness) (*Manifold, error) {
	if ec.closed() {
		return nil, ErrClosed
	}
	return smoothMeshGL(ec, mesh, sharpened)
}

// Smooth64 is the cancellable variant of Smooth64.
func (ec *ExecutionContext) Smooth64(mesh *MeshGL64, sharpened []Smoothness) (*Manifold, error) {
	if ec.closed() {
		return nil, ErrClosed
	}
	return smoothMeshGL64(ec, mesh, sharpened)
}
