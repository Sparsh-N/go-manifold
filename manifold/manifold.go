package manifold

/*
#include <manifold/manifoldc.h>
*/
import "C"

import (
	"runtime"
	"sync/atomic"
	"unsafe"
)

// Manifold is an owned handle to a manifoldc ManifoldManifold.
//
// Ownership: every function that returns a *Manifold returns a new, independent
// handle that the caller owns and should Close. If it is never closed, a
// runtime cleanup frees it after it becomes unreachable, but that runs at an
// unpredictable time and the Go GC cannot see the C++ memory behind it, so
// Close explicitly in anything long-running.
//
// Handles share geometry internally (Manifold's C++ objects are reference
// counted), so closing an operand after a transform or Boolean does not affect
// the result.
//
// Laziness: transforms and Booleans only build a CSG tree; the geometry is
// computed by the first call that needs it (Status, Volume, BoundingBox, Mesh,
// IsEmpty). That call can take a long time and, being a cgo call, cannot be
// interrupted.
//
// Concurrency: distinct handles may be used from different goroutines, including
// handles that share subtrees (Manifold guards its lazy evaluation with a mutex).
// Close must not run concurrently with any other method on the same handle.
type Manifold struct {
	ptr     *C.ManifoldManifold
	cleanup runtime.Cleanup
}

// liveHandles counts C manifolds allocated by this package and not yet freed.
// Tests use it to check that Close and the GC cleanup both free exactly once.
var liveHandles atomic.Int64

func newMem() unsafe.Pointer { return unsafe.Pointer(C.manifold_alloc_manifold()) }

// freeManifold destructs and frees a C manifold. It must be called exactly once
// per pointer: either from Close or from the GC cleanup, never both.
func freeManifold(p *C.ManifoldManifold) {
	C.manifold_delete_manifold(p)
	liveHandles.Add(-1)
}

// wrap takes ownership of p and returns a handle with a GC cleanup attached.
// The cleanup captures only p, not m; capturing m would keep m reachable
// forever and the cleanup would never run.
func wrap(p *C.ManifoldManifold) *Manifold {
	liveHandles.Add(1)
	m := &Manifold{ptr: p}
	m.cleanup = runtime.AddCleanup(m, freeManifold, p)
	return m
}

// Close frees the underlying C manifold. It is idempotent and safe on a nil
// receiver. After Close, other methods return ErrClosed.
func (m *Manifold) Close() error {
	if m == nil || m.ptr == nil {
		return nil
	}
	// Cancel the cleanup first so it can never also free p.
	m.cleanup.Stop()
	freeManifold(m.ptr)
	m.ptr = nil
	return nil
}

func (m *Manifold) closed() bool { return m == nil || m.ptr == nil }

// checked wraps a freshly constructed primitive and returns its status as an
// error. Primitives are evaluated at construction, so this is cheap, and it
// surfaces bad parameters (for example a negative size) at the call site.
func checked(p *C.ManifoldManifold) (*Manifold, error) {
	m := wrap(p)
	if err := statusErr(C.manifold_status(m.ptr)); err != nil {
		m.Close()
		return nil, err
	}
	return m, nil
}

func cbool(b bool) C.int {
	if b {
		return 1
	}
	return 0
}

// Cube returns an axis-aligned box of size x by y by z. If center is false
// its minimum corner is at the origin; otherwise it is centred on the origin.
// Negative or all-zero sizes return InvalidConstruction.
func Cube(x, y, z float64, center bool) (*Manifold, error) {
	return checked(C.manifold_cube(newMem(), C.double(x), C.double(y), C.double(z), cbool(center)))
}

// Sphere returns a sphere of the given radius centred on the origin. segments
// is the number of segments around the equator; 0 uses Manifold's default for
// the radius. A non-positive radius returns InvalidConstruction.
func Sphere(radius float64, segments int) (*Manifold, error) {
	return checked(C.manifold_sphere(newMem(), C.double(radius), C.int(segments)))
}

// Cylinder returns a cylinder (or cone, if the radii differ) along +Z.
// segments is the number of sides; 0 uses Manifold's default. If center is
// true it spans z = -height/2 .. height/2, otherwise 0 .. height. A
// non-positive height or invalid radii return InvalidConstruction.
func Cylinder(height, radiusLow, radiusHigh float64, segments int, center bool) (*Manifold, error) {
	return checked(C.manifold_cylinder(newMem(), C.double(height), C.double(radiusLow),
		C.double(radiusHigh), C.int(segments), cbool(center)))
}

// Translate returns a copy of m moved by (x, y, z).
func (m *Manifold) Translate(x, y, z float64) (*Manifold, error) {
	if m.closed() {
		return nil, ErrClosed
	}
	p := C.manifold_translate(newMem(), m.ptr, C.double(x), C.double(y), C.double(z))
	runtime.KeepAlive(m)
	return wrap(p), nil
}

// Rotate returns a copy of m rotated by the given angles in degrees about the
// X, then Y, then Z axes. Multiples of 90 degrees are exact.
func (m *Manifold) Rotate(xDeg, yDeg, zDeg float64) (*Manifold, error) {
	if m.closed() {
		return nil, ErrClosed
	}
	p := C.manifold_rotate(newMem(), m.ptr, C.double(xDeg), C.double(yDeg), C.double(zDeg))
	runtime.KeepAlive(m)
	return wrap(p), nil
}

// Scale returns a copy of m scaled by (x, y, z) about the origin.
func (m *Manifold) Scale(x, y, z float64) (*Manifold, error) {
	if m.closed() {
		return nil, ErrClosed
	}
	p := C.manifold_scale(newMem(), m.ptr, C.double(x), C.double(y), C.double(z))
	runtime.KeepAlive(m)
	return wrap(p), nil
}

type booleanFn func(mem unsafe.Pointer, a, b *C.ManifoldManifold) *C.ManifoldManifold

func (m *Manifold) boolean(other *Manifold, op booleanFn) (*Manifold, error) {
	if m.closed() || other.closed() {
		return nil, ErrClosed
	}
	p := op(newMem(), m.ptr, other.ptr)
	runtime.KeepAlive(m)
	runtime.KeepAlive(other)
	return wrap(p), nil
}

// Union returns m ∪ other. The result is lazy; see the Manifold docs.
func (m *Manifold) Union(other *Manifold) (*Manifold, error) {
	return m.boolean(other, func(mem unsafe.Pointer, a, b *C.ManifoldManifold) *C.ManifoldManifold {
		return C.manifold_union(mem, a, b)
	})
}

// Difference returns m − other. The result is lazy; see the Manifold docs.
func (m *Manifold) Difference(other *Manifold) (*Manifold, error) {
	return m.boolean(other, func(mem unsafe.Pointer, a, b *C.ManifoldManifold) *C.ManifoldManifold {
		return C.manifold_difference(mem, a, b)
	})
}

// Intersection returns m ∩ other. The result is lazy; see the Manifold docs.
func (m *Manifold) Intersection(other *Manifold) (*Manifold, error) {
	return m.boolean(other, func(mem unsafe.Pointer, a, b *C.ManifoldManifold) *C.ManifoldManifold {
		return C.manifold_intersection(mem, a, b)
	})
}

// Status forces evaluation of m and returns its error status, or nil if the
// geometry is valid. Later calls are cheap.
func (m *Manifold) Status() error {
	if m.closed() {
		return ErrClosed
	}
	err := statusErr(C.manifold_status(m.ptr))
	runtime.KeepAlive(m)
	return err
}

// IsEmpty reports whether m has no geometry (for example A − A).
func (m *Manifold) IsEmpty() (bool, error) {
	if err := m.Status(); err != nil {
		return false, err
	}
	empty := C.manifold_is_empty(m.ptr) != 0
	runtime.KeepAlive(m)
	return empty, nil
}

// Volume returns the enclosed volume of m.
func (m *Manifold) Volume() (float64, error) {
	if err := m.Status(); err != nil {
		return 0, err
	}
	v := float64(C.manifold_volume(m.ptr))
	runtime.KeepAlive(m)
	return v, nil
}

// Box is an axis-aligned bounding box.
type Box struct {
	Min, Max [3]float64
}

// BoundingBox returns the axis-aligned bounding box of m. For an empty
// manifold the box is not finite.
func (m *Manifold) BoundingBox() (Box, error) {
	if err := m.Status(); err != nil {
		return Box{}, err
	}
	b := C.manifold_bounding_box(unsafe.Pointer(C.manifold_alloc_box()), m.ptr)
	runtime.KeepAlive(m)
	defer C.manifold_delete_box(b)
	lo, hi := C.manifold_box_min(b), C.manifold_box_max(b)
	return Box{
		Min: [3]float64{float64(lo.x), float64(lo.y), float64(lo.z)},
		Max: [3]float64{float64(hi.x), float64(hi.y), float64(hi.z)},
	}, nil
}

// Mesh is an indexed triangle mesh copied out of Manifold into Go memory.
type Mesh struct {
	// NumProp is the number of float32s per vertex in VertProperties. The
	// first three are always x, y, z; for meshes produced by this package's
	// current API it is exactly 3.
	NumProp int
	// VertProperties holds NumVert()*NumProp floats, vertex by vertex.
	VertProperties []float32
	// TriVerts holds 3 vertex indices per triangle, counter-clockwise when
	// viewed from outside.
	TriVerts []uint32
}

// NumVert returns the number of vertices.
func (s *Mesh) NumVert() int {
	if s.NumProp == 0 {
		return 0
	}
	return len(s.VertProperties) / s.NumProp
}

// NumTri returns the number of triangles.
func (s *Mesh) NumTri() int { return len(s.TriVerts) / 3 }

// Mesh evaluates m and copies its triangle mesh into Go slices. Each array is
// copied with a single cgo call (manifoldc memcpys into the Go buffer), so the
// cgo cost is constant per mesh rather than per vertex.
func (m *Manifold) Mesh() (*Mesh, error) {
	if err := m.Status(); err != nil {
		return nil, err
	}
	gl := C.manifold_get_meshgl(unsafe.Pointer(C.manifold_alloc_meshgl()), m.ptr)
	runtime.KeepAlive(m)
	defer C.manifold_delete_meshgl(gl)

	out := &Mesh{
		NumProp:        int(C.manifold_meshgl_num_prop(gl)),
		VertProperties: make([]float32, int(C.manifold_meshgl_vert_properties_length(gl))),
		TriVerts:       make([]uint32, int(C.manifold_meshgl_tri_length(gl))),
	}
	// Passing a pointer to Go memory is allowed: the buffers contain no Go
	// pointers and C does not keep them after the call returns.
	if len(out.VertProperties) > 0 {
		C.manifold_meshgl_vert_properties(unsafe.Pointer(&out.VertProperties[0]), gl)
	}
	if len(out.TriVerts) > 0 {
		C.manifold_meshgl_tri_verts(unsafe.Pointer(&out.TriVerts[0]), gl)
	}
	return out, nil
}
