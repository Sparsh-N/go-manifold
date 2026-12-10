package manifold

/*
#include <manifold/manifoldc.h>
*/
import "C"

import "unsafe"

// This file exists for tests only: it evaluates Box and Rect operations with
// Manifold's own C functions, so types_test.go can check the Go ports
// against them on random inputs. (Test files cannot use cgo.)

type boxRef struct {
	Size, Center                                             Vec3
	Scale                                                    float64
	Contains, ContainsBox, Overlaps, OverlapsPointXY, Finite bool
	Include, Union, Transform, Translate, Mul                Box
}

func cBox(b Box) *C.ManifoldBox {
	return C.manifold_box(unsafe.Pointer(C.manifold_alloc_box()),
		C.double(b.Min.X), C.double(b.Min.Y), C.double(b.Min.Z),
		C.double(b.Max.X), C.double(b.Max.Y), C.double(b.Max.Z))
}

func boxFromCAndFree(b *C.ManifoldBox) Box {
	defer C.manifold_delete_box(b)
	return Box{vec3FromC(C.manifold_box_min(b)), vec3FromC(C.manifold_box_max(b))}
}

// cBoxReference computes every Box operation on (b, p, o, t, v) in C. b and o
// must be normalised (Min <= Max), because manifold_box sorts its corners.
func cBoxReference(b Box, p Vec3, o Box, t Mat3x4, v Vec3) boxRef {
	cb, co := cBox(b), cBox(o)
	defer C.manifold_delete_box(cb)
	defer C.manifold_delete_box(co)
	r := boxRef{
		Size:            vec3FromC(C.manifold_box_dimensions(cb)),
		Center:          vec3FromC(C.manifold_box_center(cb)),
		Scale:           float64(C.manifold_box_scale(cb)),
		Contains:        C.manifold_box_contains_pt(cb, C.double(p.X), C.double(p.Y), C.double(p.Z)) != 0,
		ContainsBox:     C.manifold_box_contains_box(cb, co) != 0,
		Overlaps:        C.manifold_box_does_overlap_box(cb, co) != 0,
		OverlapsPointXY: C.manifold_box_does_overlap_pt(cb, C.double(p.X), C.double(p.Y), C.double(p.Z)) != 0,
		Finite:          C.manifold_box_is_finite(cb) != 0,
		Union:           boxFromCAndFree(C.manifold_box_union(unsafe.Pointer(C.manifold_alloc_box()), cb, co)),
		Transform: boxFromCAndFree(C.manifold_box_transform(unsafe.Pointer(C.manifold_alloc_box()), cb,
			C.double(t[0].X), C.double(t[0].Y), C.double(t[0].Z),
			C.double(t[1].X), C.double(t[1].Y), C.double(t[1].Z),
			C.double(t[2].X), C.double(t[2].Y), C.double(t[2].Z),
			C.double(t[3].X), C.double(t[3].Y), C.double(t[3].Z))),
		Translate: boxFromCAndFree(C.manifold_box_translate(unsafe.Pointer(C.manifold_alloc_box()), cb,
			C.double(v.X), C.double(v.Y), C.double(v.Z))),
		Mul: boxFromCAndFree(C.manifold_box_mul(unsafe.Pointer(C.manifold_alloc_box()), cb,
			C.double(v.X), C.double(v.Y), C.double(v.Z))),
	}
	// include_pt mutates its argument, so it runs last.
	C.manifold_box_include_pt(cb, C.double(p.X), C.double(p.Y), C.double(p.Z))
	r.Include = Box{vec3FromC(C.manifold_box_min(cb)), vec3FromC(C.manifold_box_max(cb))}
	return r
}

type rectRef struct {
	Size, Center                                 Vec2
	Scale                                        float64
	Contains, ContainsRect, Overlaps, Empty, Fin bool
	Include, Union, Transform, Translate, Mul    Rect
}

func cRect(r Rect) *C.ManifoldRect {
	return C.manifold_rect(unsafe.Pointer(C.manifold_alloc_rect()),
		C.double(r.Min.X), C.double(r.Min.Y), C.double(r.Max.X), C.double(r.Max.Y))
}

func rectFromCAndFree(r *C.ManifoldRect) Rect {
	defer C.manifold_delete_rect(r)
	return Rect{vec2FromC(C.manifold_rect_min(r)), vec2FromC(C.manifold_rect_max(r))}
}

// cRectReference computes every Rect operation in C; see cBoxReference.
func cRectReference(r Rect, p Vec2, o Rect, t Mat2x3, v Vec2) rectRef {
	cr, co := cRect(r), cRect(o)
	defer C.manifold_delete_rect(cr)
	defer C.manifold_delete_rect(co)
	out := rectRef{
		Size:         vec2FromC(C.manifold_rect_dimensions(cr)),
		Center:       vec2FromC(C.manifold_rect_center(cr)),
		Scale:        float64(C.manifold_rect_scale(cr)),
		Contains:     C.manifold_rect_contains_pt(cr, C.double(p.X), C.double(p.Y)) != 0,
		ContainsRect: C.manifold_rect_contains_rect(cr, co) != 0,
		Overlaps:     C.manifold_rect_does_overlap_rect(cr, co) != 0,
		Empty:        C.manifold_rect_is_empty(cr) != 0,
		Fin:          C.manifold_rect_is_finite(cr) != 0,
		Union:        rectFromCAndFree(C.manifold_rect_union(unsafe.Pointer(C.manifold_alloc_rect()), cr, co)),
		Transform: rectFromCAndFree(C.manifold_rect_transform(unsafe.Pointer(C.manifold_alloc_rect()), cr,
			C.double(t[0].X), C.double(t[0].Y), C.double(t[1].X), C.double(t[1].Y),
			C.double(t[2].X), C.double(t[2].Y))),
		Translate: rectFromCAndFree(C.manifold_rect_translate(unsafe.Pointer(C.manifold_alloc_rect()), cr,
			C.double(v.X), C.double(v.Y))),
		Mul: rectFromCAndFree(C.manifold_rect_mul(unsafe.Pointer(C.manifold_alloc_rect()), cr,
			C.double(v.X), C.double(v.Y))),
	}
	C.manifold_rect_include_pt(cr, C.double(p.X), C.double(p.Y))
	out.Include = Rect{vec2FromC(C.manifold_rect_min(cr)), vec2FromC(C.manifold_rect_max(cr))}
	return out
}
