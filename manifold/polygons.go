package manifold

/*
#include <manifold/manifoldc.h>
*/
import "C"

import (
	"runtime"
	"unsafe"
)

// SimplePolygon is a closed polygon: a single contour of points, with the
// last point implicitly joined to the first. Counter-clockwise contours are
// outlines and clockwise contours are holes, under the default fill rules.
type SimplePolygon []Vec2

// Polygons is a set of contours, interpreted together (outlines plus holes).
// It is a plain Go value; the C ManifoldSimplePolygon and ManifoldPolygons
// types are built only for the duration of a call.
type Polygons []SimplePolygon

// toC builds a C ManifoldPolygons from ps. The caller must free the result
// with C.manifold_delete_polygons. manifoldc copies the points at every
// step, so no Go memory is retained by C.
func (ps Polygons) toC() *C.ManifoldPolygons {
	simple := make([]*C.ManifoldSimplePolygon, len(ps))
	for i, poly := range ps {
		simple[i] = poly.toC()
	}
	// simple is Go memory holding C pointers, which cgo allows passing to C.
	var first **C.ManifoldSimplePolygon
	if len(simple) > 0 {
		first = &simple[0]
	}
	out := C.manifold_polygons(unsafe.Pointer(C.manifold_alloc_polygons()), first, C.size_t(len(simple)))
	for _, s := range simple {
		C.manifold_delete_simple_polygon(s)
	}
	return out
}

// toC builds a C ManifoldSimplePolygon from p. The caller must free it with
// C.manifold_delete_simple_polygon.
func (p SimplePolygon) toC() *C.ManifoldSimplePolygon {
	pts := make([]C.ManifoldVec2, len(p))
	for j, v := range p {
		pts[j] = C.ManifoldVec2{x: C.double(v.X), y: C.double(v.Y)}
	}
	return C.manifold_simple_polygon(unsafe.Pointer(C.manifold_alloc_simple_polygon()),
		(*C.ManifoldVec2)(first(pts)), C.size_t(len(pts)))
}

// polygonsFromC copies a C ManifoldPolygons into Go and frees it. manifoldc
// has no bulk accessor for polygons, so this is one cgo call per point.
func polygonsFromC(p *C.ManifoldPolygons) Polygons {
	defer C.manifold_delete_polygons(p)
	n := int(C.manifold_polygons_length(p))
	out := make(Polygons, n)
	for i := range n {
		k := int(C.manifold_polygons_simple_length(p, C.size_t(i)))
		poly := make(SimplePolygon, k)
		for j := range k {
			poly[j] = vec2FromC(C.manifold_polygons_get_point(p, C.size_t(i), C.size_t(j)))
		}
		out[i] = poly
	}
	return out
}

// Triangulate triangulates polygons (outlines plus holes) and returns vertex
// index triples. Indices count points across all contours in order: the
// first contour's points are 0..len(ps[0])-1, and so on. epsilon is the
// precision; a negative value lets Manifold choose. Triangles are
// counter-clockwise.
func Triangulate(ps Polygons, epsilon float64) [][3]int {
	cps := ps.toC()
	defer C.manifold_delete_polygons(cps)
	t := C.manifold_triangulate(unsafe.Pointer(C.manifold_alloc_triangulation()), cps, C.double(epsilon))
	defer C.manifold_delete_triangulation(t)

	n := int(C.manifold_triangulation_num_tri(t))
	if n == 0 {
		return nil
	}
	flat := make([]C.int, 3*n)
	C.manifold_triangulation_tri_verts(unsafe.Pointer(&flat[0]), t)
	out := make([][3]int, n)
	for i := range out {
		out[i] = [3]int{int(flat[3*i]), int(flat[3*i+1]), int(flat[3*i+2])}
	}
	runtime.KeepAlive(flat)
	return out
}
