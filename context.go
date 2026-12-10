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
// Cancel, Cancelled and Progress are safe to call from any goroutine, while an
// evaluation runs and even while Close runs: after Close they return
// ErrClosed. Cancellation is sticky: once cancelled, every later evaluation
// through this context returns Cancelled, so use a fresh context per
// evaluation.
//
// To tie an evaluation to a context.Context, use NewExecutionContextFrom, or
// Manifold.StatusContext, which manages one for you.
type ExecutionContext struct {
	// mu serialises Cancel, Cancelled and Progress with Close, so a
	// cancellation arriving from another goroutine can never touch the C++
	// object after it is freed.
	mu      sync.Mutex
	ptr     *C.ManifoldExecutionContext
	cleanup runtime.Cleanup
	// stop stops watching the context.Context given to
	// NewExecutionContextFrom; nil otherwise.
	stop func() bool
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

// NewExecutionContextFrom returns a new ExecutionContext that is cancelled
// when ctx is done, so an evaluation run through it (LevelSet, OfMeshGL,
// Smooth, or a Manifold attached with WithContext) stops soon after ctx is
// cancelled or times out, returning Cancelled. Close it when the evaluation
// returns; that also stops watching ctx.
func NewExecutionContextFrom(ctx context.Context) *ExecutionContext {
	ec := NewExecutionContext()
	if ctx.Err() != nil {
		ec.Cancel() // synchronously, so the very first check sees it
	}
	// The closure keeps ec reachable until ctx is done or Close calls stop.
	ec.stop = context.AfterFunc(ctx, func() { ec.Cancel() })
	return ec
}

// Close frees the context. It is idempotent and safe on a nil receiver. It
// must not run concurrently with an evaluation that uses the context; it may
// run concurrently with Cancel, Cancelled and Progress.
func (ec *ExecutionContext) Close() error {
	if ec == nil {
		return nil
	}
	if ec.stop != nil {
		// A cancel that has already started may still be running; it takes
		// mu, so it either finishes before the free below or sees ptr nil.
		ec.stop()
	}
	ec.mu.Lock()
	defer ec.mu.Unlock()
	if ec.ptr == nil {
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
	if ec == nil {
		return ErrClosed
	}
	ec.mu.Lock()
	defer ec.mu.Unlock()
	if ec.ptr == nil {
		return ErrClosed
	}
	C.manifold_execution_context_cancel(ec.ptr)
	runtime.KeepAlive(ec)
	return nil
}

// Cancelled reports whether cancellation has been requested.
func (ec *ExecutionContext) Cancelled() (bool, error) {
	if ec == nil {
		return false, ErrClosed
	}
	ec.mu.Lock()
	defer ec.mu.Unlock()
	if ec.ptr == nil {
		return false, ErrClosed
	}
	c := C.manifold_execution_context_cancelled(ec.ptr) != 0
	runtime.KeepAlive(ec)
	return c, nil
}

// Progress returns the progress of the current evaluation in [0, 1]. It is 1
// when no work is pending.
func (ec *ExecutionContext) Progress() (float64, error) {
	if ec == nil {
		return 0, ErrClosed
	}
	ec.mu.Lock()
	defer ec.mu.Unlock()
	if ec.ptr == nil {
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
	ec := NewExecutionContextFrom(ctx)
	defer ec.Close() // also stops watching ctx; see ExecutionContext.mu
	w, err := m.WithContext(ec)
	if err != nil {
		return err
	}
	defer w.Close()

	err = w.Status()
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
