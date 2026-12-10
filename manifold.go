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
// computed by the first call that needs it (Status and every query method).
// That call can take a long time. Use StatusContext to make it cancellable.
//
// Concurrency: distinct handles may be used from different goroutines, including
// handles that share subtrees (Manifold guards its lazy evaluation with a mutex).
// Close must not run concurrently with any other method on the same handle.
type Manifold struct {
	ptr     *C.ManifoldManifold
	cleanup runtime.Cleanup
}

// liveHandles counts C objects owned by this package's handle types
// (Manifold, CrossSection, ExecutionContext) and not yet freed. Tests use it
// to check that Close and the GC cleanup both free exactly once.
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

// checked wraps a freshly constructed manifold and returns its status as an
// error, closing it on failure. It is used for constructors whose input comes
// from the caller (primitives, meshes, level sets, files), so bad input is
// reported at the call site rather than at first use.
func checked(p *C.ManifoldManifold) (*Manifold, error) {
	m := wrap(p)
	if err := statusErr(C.manifold_status(m.ptr)); err != nil {
		m.Close()
		return nil, err
	}
	return m, nil
}

// derive runs a C operation that reads m and constructs a new manifold.
// runtime.KeepAlive keeps m (and so its cleanup) alive until C has returned;
// without it the GC could free m.ptr mid-call.
func (m *Manifold) derive(op func(mem unsafe.Pointer, p *C.ManifoldManifold) *C.ManifoldManifold) (*Manifold, error) {
	if m.closed() {
		return nil, ErrClosed
	}
	p := op(newMem(), m.ptr)
	runtime.KeepAlive(m)
	return wrap(p), nil
}

// derive2 is derive for operations on two manifolds.
func (m *Manifold) derive2(other *Manifold, op func(mem unsafe.Pointer, a, b *C.ManifoldManifold) *C.ManifoldManifold) (*Manifold, error) {
	if m.closed() || other.closed() {
		return nil, ErrClosed
	}
	p := op(newMem(), m.ptr, other.ptr)
	runtime.KeepAlive(m)
	runtime.KeepAlive(other)
	return wrap(p), nil
}

// query forces evaluation of m and then reads a value from it. Every info
// method goes through here so an invalid manifold reports its status error
// instead of a meaningless zero.
func query[T any](m *Manifold, f func(p *C.ManifoldManifold) T) (T, error) {
	var zero T
	if err := m.Status(); err != nil {
		return zero, err
	}
	v := f(m.ptr)
	runtime.KeepAlive(m)
	return v, nil
}

// ---- Constructors ----

// Empty returns a manifold with no geometry.
func Empty() *Manifold { return wrap(C.manifold_empty(newMem())) }

// Tetrahedron returns a tetrahedron centred on the origin with one vertex at
// (1, 1, 1).
func Tetrahedron() *Manifold { return wrap(C.manifold_tetrahedron(newMem())) }

// Cube returns an axis-aligned box of size x by y by z. If center is false
// its minimum corner is at the origin; otherwise it is centred on the origin.
// Negative or all-zero sizes return InvalidConstruction.
func Cube(x, y, z float64, center bool) (*Manifold, error) {
	return checked(C.manifold_cube(newMem(), C.double(x), C.double(y), C.double(z), cbool(center)))
}

// Sphere returns a sphere of the given radius centred on the origin. segments
// is the number of segments around the equator; 0 uses the global circular
// defaults (see SetCircularSegments). A non-positive radius returns
// InvalidConstruction.
func Sphere(radius float64, segments int) (*Manifold, error) {
	return checked(C.manifold_sphere(newMem(), C.double(radius), C.int(segments)))
}

// Cylinder returns a cylinder (or cone, if the radii differ) along +Z.
// segments is the number of sides; 0 uses the global circular defaults. If
// center is true it spans z = -height/2 .. height/2, otherwise 0 .. height. A
// non-positive height or invalid radii return InvalidConstruction.
func Cylinder(height, radiusLow, radiusHigh float64, segments int, center bool) (*Manifold, error) {
	return checked(C.manifold_cylinder(newMem(), C.double(height), C.double(radiusLow),
		C.double(radiusHigh), C.int(segments), cbool(center)))
}

// Clone returns a new handle to the same geometry (manifold_copy). It is cheap:
// the geometry is shared, not duplicated. Use it when two owners need to Close
// independently.
func (m *Manifold) Clone() (*Manifold, error) {
	return m.derive(func(mem unsafe.Pointer, p *C.ManifoldManifold) *C.ManifoldManifold {
		return C.manifold_copy(mem, p)
	})
}

// AsOriginal returns a copy of m that is treated as a new original mesh: it
// gets a new original ID and its faces are re-grouped (manifold_as_original).
func (m *Manifold) AsOriginal() (*Manifold, error) {
	return m.derive(func(mem unsafe.Pointer, p *C.ManifoldManifold) *C.ManifoldManifold {
		return C.manifold_as_original(mem, p)
	})
}

// ---- Transforms ----

// Translate returns a copy of m moved by (x, y, z).
func (m *Manifold) Translate(x, y, z float64) (*Manifold, error) {
	return m.derive(func(mem unsafe.Pointer, p *C.ManifoldManifold) *C.ManifoldManifold {
		return C.manifold_translate(mem, p, C.double(x), C.double(y), C.double(z))
	})
}

// Rotate returns a copy of m rotated by the given angles in degrees about the
// X, then Y, then Z axes. Multiples of 90 degrees are exact.
func (m *Manifold) Rotate(xDeg, yDeg, zDeg float64) (*Manifold, error) {
	return m.derive(func(mem unsafe.Pointer, p *C.ManifoldManifold) *C.ManifoldManifold {
		return C.manifold_rotate(mem, p, C.double(xDeg), C.double(yDeg), C.double(zDeg))
	})
}

// Scale returns a copy of m scaled by (x, y, z) about the origin.
func (m *Manifold) Scale(x, y, z float64) (*Manifold, error) {
	return m.derive(func(mem unsafe.Pointer, p *C.ManifoldManifold) *C.ManifoldManifold {
		return C.manifold_scale(mem, p, C.double(x), C.double(y), C.double(z))
	})
}

// Transform returns a copy of m with the affine transform t applied.
func (m *Manifold) Transform(t Mat3x4) (*Manifold, error) {
	return m.derive(func(mem unsafe.Pointer, p *C.ManifoldManifold) *C.ManifoldManifold {
		return C.manifold_transform(mem, p,
			C.double(t[0].X), C.double(t[0].Y), C.double(t[0].Z),
			C.double(t[1].X), C.double(t[1].Y), C.double(t[1].Z),
			C.double(t[2].X), C.double(t[2].Y), C.double(t[2].Z),
			C.double(t[3].X), C.double(t[3].Y), C.double(t[3].Z))
	})
}

// Mirror returns a copy of m reflected across the plane through the origin
// with the given normal. A zero normal returns an empty manifold.
func (m *Manifold) Mirror(normal Vec3) (*Manifold, error) {
	return m.derive(func(mem unsafe.Pointer, p *C.ManifoldManifold) *C.ManifoldManifold {
		return C.manifold_mirror(mem, p, C.double(normal.X), C.double(normal.Y), C.double(normal.Z))
	})
}

// ---- Booleans ----

// Boolean returns m <op> other.
func (m *Manifold) Boolean(other *Manifold, op OpType) (*Manifold, error) {
	if !op.valid() {
		return nil, errInvalidArg("Boolean", "unknown OpType")
	}
	return m.derive2(other, func(mem unsafe.Pointer, a, b *C.ManifoldManifold) *C.ManifoldManifold {
		return C.manifold_boolean(mem, a, b, C.ManifoldOpType(op))
	})
}

// Union returns m ∪ other. The result is lazy; see the Manifold docs.
func (m *Manifold) Union(other *Manifold) (*Manifold, error) {
	return m.derive2(other, func(mem unsafe.Pointer, a, b *C.ManifoldManifold) *C.ManifoldManifold {
		return C.manifold_union(mem, a, b)
	})
}

// Difference returns m − other. The result is lazy; see the Manifold docs.
func (m *Manifold) Difference(other *Manifold) (*Manifold, error) {
	return m.derive2(other, func(mem unsafe.Pointer, a, b *C.ManifoldManifold) *C.ManifoldManifold {
		return C.manifold_difference(mem, a, b)
	})
}

// Intersection returns m ∩ other. The result is lazy; see the Manifold docs.
func (m *Manifold) Intersection(other *Manifold) (*Manifold, error) {
	return m.derive2(other, func(mem unsafe.Pointer, a, b *C.ManifoldManifold) *C.ManifoldManifold {
		return C.manifold_intersection(mem, a, b)
	})
}

// ---- Status and info ----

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
	return query(m, func(p *C.ManifoldManifold) bool { return C.manifold_is_empty(p) != 0 })
}

// Volume returns the enclosed volume of m.
func (m *Manifold) Volume() (float64, error) {
	return query(m, func(p *C.ManifoldManifold) float64 { return float64(C.manifold_volume(p)) })
}

// SurfaceArea returns the surface area of m.
func (m *Manifold) SurfaceArea() (float64, error) {
	return query(m, func(p *C.ManifoldManifold) float64 { return float64(C.manifold_surface_area(p)) })
}

// Genus returns the topological genus (number of handles) of m.
func (m *Manifold) Genus() (int, error) {
	return query(m, func(p *C.ManifoldManifold) int { return int(C.manifold_genus(p)) })
}

// NumVert returns the number of unique vertex positions.
func (m *Manifold) NumVert() (int, error) {
	return query(m, func(p *C.ManifoldManifold) int { return int(C.manifold_num_vert(p)) })
}

// NumEdge returns the number of edges.
func (m *Manifold) NumEdge() (int, error) {
	return query(m, func(p *C.ManifoldManifold) int { return int(C.manifold_num_edge(p)) })
}

// NumTri returns the number of triangles.
func (m *Manifold) NumTri() (int, error) {
	return query(m, func(p *C.ManifoldManifold) int { return int(C.manifold_num_tri(p)) })
}

// NumProp returns the number of extra vertex properties (beyond x, y, z).
func (m *Manifold) NumProp() (int, error) {
	return query(m, func(p *C.ManifoldManifold) int { return int(C.manifold_num_prop(p)) })
}

// NumPropVert returns the number of property vertices, which can exceed
// NumVert where properties differ across a seam.
func (m *Manifold) NumPropVert() (int, error) {
	return query(m, func(p *C.ManifoldManifold) int { return int(C.manifold_num_prop_vert(p)) })
}

// Epsilon returns the numerical precision Manifold uses for m.
func (m *Manifold) Epsilon() (float64, error) {
	return query(m, func(p *C.ManifoldManifold) float64 { return float64(C.manifold_epsilon(p)) })
}

// Tolerance returns m's tolerance for mesh simplification.
func (m *Manifold) Tolerance() (float64, error) {
	return query(m, func(p *C.ManifoldManifold) float64 { return float64(C.manifold_get_tolerance(p)) })
}

// OriginalID returns m's original mesh ID, or -1 if m is a product of
// several originals (for example a Boolean result).
func (m *Manifold) OriginalID() (int, error) {
	return query(m, func(p *C.ManifoldManifold) int { return int(C.manifold_original_id(p)) })
}

// BoundingBox returns the axis-aligned bounding box of m. For an empty
// manifold this is EmptyBox (not finite).
func (m *Manifold) BoundingBox() (Box, error) {
	return query(m, func(p *C.ManifoldManifold) Box {
		b := C.manifold_bounding_box(unsafe.Pointer(C.manifold_alloc_box()), p)
		defer C.manifold_delete_box(b)
		return Box{vec3FromC(C.manifold_box_min(b)), vec3FromC(C.manifold_box_max(b))}
	})
}

// ReserveIDs reserves n consecutive original IDs and returns the first, for
// tagging meshes passed to OfMeshGL via RunOriginalID.
func ReserveIDs(n uint32) uint32 { return uint32(C.manifold_reserve_ids(C.uint32_t(n))) }
