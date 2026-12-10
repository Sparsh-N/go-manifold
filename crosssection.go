package manifold

/*
#include <manifold/manifoldc.h>
*/
import "C"

import (
	"runtime"
	"unsafe"
)

// CrossSection is an owned handle to a 2D region (manifoldc's
// ManifoldCrossSection, backed by Clipper2). Ownership, Close and the GC
// cleanup work exactly as for Manifold. Unlike Manifold, a CrossSection has
// no error status: invalid input yields an empty region.
type CrossSection struct {
	ptr     *C.ManifoldCrossSection
	cleanup runtime.Cleanup
}

func newCSMem() unsafe.Pointer { return unsafe.Pointer(C.manifold_alloc_cross_section()) }

func freeCrossSection(p *C.ManifoldCrossSection) {
	C.manifold_delete_cross_section(p)
	liveHandles.Add(-1)
}

// wrapCS takes ownership of p; see wrap for why the cleanup captures only p.
func wrapCS(p *C.ManifoldCrossSection) *CrossSection {
	liveHandles.Add(1)
	cs := &CrossSection{ptr: p}
	cs.cleanup = runtime.AddCleanup(cs, freeCrossSection, p)
	return cs
}

// Close frees the cross-section. It is idempotent and safe on a nil receiver.
func (cs *CrossSection) Close() error {
	if cs == nil || cs.ptr == nil {
		return nil
	}
	cs.cleanup.Stop()
	freeCrossSection(cs.ptr)
	cs.ptr = nil
	return nil
}

func (cs *CrossSection) closed() bool { return cs == nil || cs.ptr == nil }

func (cs *CrossSection) derive(op func(mem unsafe.Pointer, p *C.ManifoldCrossSection) *C.ManifoldCrossSection) (*CrossSection, error) {
	if cs.closed() {
		return nil, ErrClosed
	}
	p := op(newCSMem(), cs.ptr)
	runtime.KeepAlive(cs)
	return wrapCS(p), nil
}

func (cs *CrossSection) derive2(other *CrossSection, op func(mem unsafe.Pointer, a, b *C.ManifoldCrossSection) *C.ManifoldCrossSection) (*CrossSection, error) {
	if cs.closed() || other.closed() {
		return nil, ErrClosed
	}
	p := op(newCSMem(), cs.ptr, other.ptr)
	runtime.KeepAlive(cs)
	runtime.KeepAlive(other)
	return wrapCS(p), nil
}

func csQuery[T any](cs *CrossSection, f func(p *C.ManifoldCrossSection) T) (T, error) {
	var zero T
	if cs.closed() {
		return zero, ErrClosed
	}
	v := f(cs.ptr)
	runtime.KeepAlive(cs)
	return v, nil
}

// cCrossSectionVec builds a C vector holding copies of css. The caller frees
// it with manifold_delete_cross_section_vec.
func cCrossSectionVec(css []*CrossSection) (*C.ManifoldCrossSectionVec, error) {
	for _, cs := range css {
		if cs.closed() {
			return nil, ErrClosed
		}
	}
	v := C.manifold_cross_section_empty_vec(unsafe.Pointer(C.manifold_alloc_cross_section_vec()))
	C.manifold_cross_section_vec_reserve(v, C.size_t(len(css)))
	for _, cs := range css {
		C.manifold_cross_section_vec_push_back(v, cs.ptr)
	}
	runtime.KeepAlive(css)
	return v, nil
}

// ---- Constructors ----

// EmptyCrossSection returns an empty region.
func EmptyCrossSection() *CrossSection {
	return wrapCS(C.manifold_cross_section_empty(newCSMem()))
}

// Square returns an x by y rectangle, with its minimum corner at the origin
// or, if center is true, centred on it.
func Square(x, y float64, center bool) *CrossSection {
	return wrapCS(C.manifold_cross_section_square(newCSMem(), C.double(x), C.double(y), cbool(center)))
}

// Circle returns a circle of the given radius centred on the origin.
// segments = 0 uses the global circular defaults.
func Circle(radius float64, segments int) *CrossSection {
	return wrapCS(C.manifold_cross_section_circle(newCSMem(), C.double(radius), C.int(segments)))
}

// CrossSectionOfSimplePolygon builds a region from one contour using fill rule fr.
func CrossSectionOfSimplePolygon(p SimplePolygon, fr FillRule) (*CrossSection, error) {
	if !fr.valid() {
		return nil, errInvalidArg("CrossSectionOfSimplePolygon", "unknown FillRule")
	}
	cp := p.toC()
	defer C.manifold_delete_simple_polygon(cp)
	return wrapCS(C.manifold_cross_section_of_simple_polygon(newCSMem(), cp, C.ManifoldFillRule(fr))), nil
}

// CrossSectionOfPolygons builds a region from contours using fill rule fr.
func CrossSectionOfPolygons(ps Polygons, fr FillRule) (*CrossSection, error) {
	if !fr.valid() {
		return nil, errInvalidArg("CrossSectionOfPolygons", "unknown FillRule")
	}
	cps := ps.toC()
	defer C.manifold_delete_polygons(cps)
	return wrapCS(C.manifold_cross_section_of_polygons(newCSMem(), cps, C.ManifoldFillRule(fr))), nil
}

// Clone returns a new handle to the same region.
func (cs *CrossSection) Clone() (*CrossSection, error) {
	return cs.derive(func(mem unsafe.Pointer, p *C.ManifoldCrossSection) *C.ManifoldCrossSection {
		return C.manifold_cross_section_copy(mem, p)
	})
}

// ComposeCrossSections combines non-overlapping regions without a Boolean.
func ComposeCrossSections(css []*CrossSection) (*CrossSection, error) {
	v, err := cCrossSectionVec(css)
	if err != nil {
		return nil, err
	}
	defer C.manifold_delete_cross_section_vec(v)
	return wrapCS(C.manifold_cross_section_compose(newCSMem(), v)), nil
}

// Decompose splits the region into its disconnected parts (each outline with
// its holes). The caller owns every returned handle.
func (cs *CrossSection) Decompose() ([]*CrossSection, error) {
	if cs.closed() {
		return nil, ErrClosed
	}
	v := C.manifold_cross_section_decompose(unsafe.Pointer(C.manifold_alloc_cross_section_vec()), cs.ptr)
	runtime.KeepAlive(cs)
	defer C.manifold_delete_cross_section_vec(v)
	n := int(C.manifold_cross_section_vec_length(v))
	out := make([]*CrossSection, n)
	for i := range out {
		out[i] = wrapCS(C.manifold_cross_section_vec_get(newCSMem(), v, C.size_t(i)))
	}
	return out, nil
}

// ---- Booleans ----

// Boolean returns cs <op> other.
func (cs *CrossSection) Boolean(other *CrossSection, op OpType) (*CrossSection, error) {
	if !op.valid() {
		return nil, errInvalidArg("CrossSection.Boolean", "unknown OpType")
	}
	return cs.derive2(other, func(mem unsafe.Pointer, a, b *C.ManifoldCrossSection) *C.ManifoldCrossSection {
		return C.manifold_cross_section_boolean(mem, a, b, C.ManifoldOpType(op))
	})
}

// Union returns cs ∪ other.
func (cs *CrossSection) Union(other *CrossSection) (*CrossSection, error) {
	return cs.derive2(other, func(mem unsafe.Pointer, a, b *C.ManifoldCrossSection) *C.ManifoldCrossSection {
		return C.manifold_cross_section_union(mem, a, b)
	})
}

// Difference returns cs − other.
func (cs *CrossSection) Difference(other *CrossSection) (*CrossSection, error) {
	return cs.derive2(other, func(mem unsafe.Pointer, a, b *C.ManifoldCrossSection) *C.ManifoldCrossSection {
		return C.manifold_cross_section_difference(mem, a, b)
	})
}

// Intersection returns cs ∩ other.
func (cs *CrossSection) Intersection(other *CrossSection) (*CrossSection, error) {
	return cs.derive2(other, func(mem unsafe.Pointer, a, b *C.ManifoldCrossSection) *C.ManifoldCrossSection {
		return C.manifold_cross_section_intersection(mem, a, b)
	})
}

// BatchBooleanCrossSections applies op across all of css at once.
func BatchBooleanCrossSections(css []*CrossSection, op OpType) (*CrossSection, error) {
	if !op.valid() {
		return nil, errInvalidArg("BatchBooleanCrossSections", "unknown OpType")
	}
	v, err := cCrossSectionVec(css)
	if err != nil {
		return nil, err
	}
	defer C.manifold_delete_cross_section_vec(v)
	return wrapCS(C.manifold_cross_section_batch_boolean(newCSMem(), v, C.ManifoldOpType(op))), nil
}

// ---- Hulls ----

// Hull returns the convex hull of the region.
func (cs *CrossSection) Hull() (*CrossSection, error) {
	return cs.derive(func(mem unsafe.Pointer, p *C.ManifoldCrossSection) *C.ManifoldCrossSection {
		return C.manifold_cross_section_hull(mem, p)
	})
}

// BatchHullCrossSections returns the convex hull of all of css together.
func BatchHullCrossSections(css []*CrossSection) (*CrossSection, error) {
	v, err := cCrossSectionVec(css)
	if err != nil {
		return nil, err
	}
	defer C.manifold_delete_cross_section_vec(v)
	return wrapCS(C.manifold_cross_section_batch_hull(newCSMem(), v)), nil
}

// HullSimplePolygon returns the convex hull of one contour's points.
func HullSimplePolygon(p SimplePolygon) *CrossSection {
	cp := p.toC()
	defer C.manifold_delete_simple_polygon(cp)
	return wrapCS(C.manifold_cross_section_hull_simple_polygon(newCSMem(), cp))
}

// HullPolygons returns the convex hull of all the contours' points.
func HullPolygons(ps Polygons) *CrossSection {
	cps := ps.toC()
	defer C.manifold_delete_polygons(cps)
	return wrapCS(C.manifold_cross_section_hull_polygons(newCSMem(), cps))
}

// ---- Transforms ----

// Translate returns the region moved by (x, y).
func (cs *CrossSection) Translate(x, y float64) (*CrossSection, error) {
	return cs.derive(func(mem unsafe.Pointer, p *C.ManifoldCrossSection) *C.ManifoldCrossSection {
		return C.manifold_cross_section_translate(mem, p, C.double(x), C.double(y))
	})
}

// Rotate returns the region rotated counter-clockwise by deg degrees about
// the origin.
func (cs *CrossSection) Rotate(deg float64) (*CrossSection, error) {
	return cs.derive(func(mem unsafe.Pointer, p *C.ManifoldCrossSection) *C.ManifoldCrossSection {
		return C.manifold_cross_section_rotate(mem, p, C.double(deg))
	})
}

// Scale returns the region scaled by (x, y) about the origin.
func (cs *CrossSection) Scale(x, y float64) (*CrossSection, error) {
	return cs.derive(func(mem unsafe.Pointer, p *C.ManifoldCrossSection) *C.ManifoldCrossSection {
		return C.manifold_cross_section_scale(mem, p, C.double(x), C.double(y))
	})
}

// Mirror returns the region reflected across the line through the origin
// perpendicular to axis. A zero axis gives an empty region.
func (cs *CrossSection) Mirror(axis Vec2) (*CrossSection, error) {
	return cs.derive(func(mem unsafe.Pointer, p *C.ManifoldCrossSection) *C.ManifoldCrossSection {
		return C.manifold_cross_section_mirror(mem, p, C.double(axis.X), C.double(axis.Y))
	})
}

// Transform returns the region with the affine transform t applied.
func (cs *CrossSection) Transform(t Mat2x3) (*CrossSection, error) {
	return cs.derive(func(mem unsafe.Pointer, p *C.ManifoldCrossSection) *C.ManifoldCrossSection {
		return C.manifold_cross_section_transform(mem, p,
			C.double(t[0].X), C.double(t[0].Y), C.double(t[1].X), C.double(t[1].Y),
			C.double(t[2].X), C.double(t[2].Y))
	})
}

// Warp returns the region with every vertex moved by f. f is called during
// this call only; panics are returned as *PanicError.
func (cs *CrossSection) Warp(f func(Vec2) Vec2) (*CrossSection, error) {
	if cs.closed() {
		return nil, ErrClosed
	}
	if f == nil {
		return nil, errInvalidArg("CrossSection.Warp", "nil function")
	}
	cb := &callback{op: "CrossSection.Warp", warp2: f}
	var p *C.ManifoldCrossSection
	err := cb.run(func(h C.uintptr_t) { p = cCrossSectionWarp(newCSMem(), cs.ptr, h) })
	runtime.KeepAlive(cs)
	r := wrapCS(p)
	if err != nil {
		r.Close()
		return nil, err
	}
	return r, nil
}

// Simplify removes vertices that deviate from their neighbours' line by
// less than epsilon.
func (cs *CrossSection) Simplify(epsilon float64) (*CrossSection, error) {
	return cs.derive(func(mem unsafe.Pointer, p *C.ManifoldCrossSection) *C.ManifoldCrossSection {
		return C.manifold_cross_section_simplify(mem, p, C.double(epsilon))
	})
}

// Offset grows (delta > 0) or shrinks (delta < 0) the region. jt sets the
// corner style; miterLimit bounds JoinMiter spikes (in multiples of delta);
// segments sets the arc resolution for JoinRound (0 = global defaults).
func (cs *CrossSection) Offset(delta float64, jt JoinType, miterLimit float64, segments int) (*CrossSection, error) {
	if !jt.valid() {
		return nil, errInvalidArg("CrossSection.Offset", "unknown JoinType")
	}
	return cs.derive(func(mem unsafe.Pointer, p *C.ManifoldCrossSection) *C.ManifoldCrossSection {
		return C.manifold_cross_section_offset(mem, p, C.double(delta), C.ManifoldJoinType(jt),
			C.double(miterLimit), C.int(segments))
	})
}

// ---- Info ----

// Area returns the region's area.
func (cs *CrossSection) Area() (float64, error) {
	return csQuery(cs, func(p *C.ManifoldCrossSection) float64 { return float64(C.manifold_cross_section_area(p)) })
}

// NumVert returns the total number of vertices across all contours.
func (cs *CrossSection) NumVert() (int, error) {
	return csQuery(cs, func(p *C.ManifoldCrossSection) int { return int(C.manifold_cross_section_num_vert(p)) })
}

// NumContour returns the number of contours (outlines plus holes).
func (cs *CrossSection) NumContour() (int, error) {
	return csQuery(cs, func(p *C.ManifoldCrossSection) int { return int(C.manifold_cross_section_num_contour(p)) })
}

// IsEmpty reports whether the region is empty.
func (cs *CrossSection) IsEmpty() (bool, error) {
	return csQuery(cs, func(p *C.ManifoldCrossSection) bool { return C.manifold_cross_section_is_empty(p) != 0 })
}

// Bounds returns the region's bounding rectangle.
func (cs *CrossSection) Bounds() (Rect, error) {
	return csQuery(cs, func(p *C.ManifoldCrossSection) Rect {
		r := C.manifold_cross_section_bounds(unsafe.Pointer(C.manifold_alloc_rect()), p)
		defer C.manifold_delete_rect(r)
		return Rect{vec2FromC(C.manifold_rect_min(r)), vec2FromC(C.manifold_rect_max(r))}
	})
}

// ToPolygons returns the region's contours.
func (cs *CrossSection) ToPolygons() (Polygons, error) {
	return csQuery(cs, func(p *C.ManifoldCrossSection) Polygons {
		return polygonsFromC(C.manifold_cross_section_to_polygons(unsafe.Pointer(C.manifold_alloc_polygons()), p))
	})
}

// Extrude sweeps the region up to the given height; see the package Extrude.
func (cs *CrossSection) Extrude(height float64, slices int, twistDeg float64, scaleTop Vec2) (*Manifold, error) {
	ps, err := cs.ToPolygons()
	if err != nil {
		return nil, err
	}
	return Extrude(ps, height, slices, twistDeg, scaleTop)
}

// Revolve sweeps the region around the Y axis; see the package Revolve.
func (cs *CrossSection) Revolve(segments int, revolveDeg float64) (*Manifold, error) {
	ps, err := cs.ToPolygons()
	if err != nil {
		return nil, err
	}
	return Revolve(ps, segments, revolveDeg)
}
