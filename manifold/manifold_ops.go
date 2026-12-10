package manifold

/*
#include <manifold/manifoldc.h>
*/
import "C"

import (
	"runtime"
	"unsafe"
)

// cManifoldVec builds a C ManifoldManifoldVec holding copies of ms (cheap:
// geometry is shared). The caller frees it with manifold_delete_manifold_vec.
func cManifoldVec(ms []*Manifold) (*C.ManifoldManifoldVec, error) {
	for _, m := range ms {
		if m.closed() {
			return nil, ErrClosed
		}
	}
	v := C.manifold_manifold_empty_vec(unsafe.Pointer(C.manifold_alloc_manifold_vec()))
	C.manifold_manifold_vec_reserve(v, C.size_t(len(ms)))
	for _, m := range ms {
		C.manifold_manifold_vec_push_back(v, m.ptr)
	}
	runtime.KeepAlive(ms)
	return v, nil
}

// manifoldsFromVec wraps every element of v as a new handle and frees v.
func manifoldsFromVec(v *C.ManifoldManifoldVec) []*Manifold {
	defer C.manifold_delete_manifold_vec(v)
	n := int(C.manifold_manifold_vec_length(v))
	out := make([]*Manifold, n)
	for i := range out {
		out[i] = wrap(C.manifold_manifold_vec_get(newMem(), v, C.size_t(i)))
	}
	return out
}

// BatchBoolean applies op across all of ms at once, which is faster than
// chaining pairwise Booleans. For Subtract, the first manifold minus all
// others.
func BatchBoolean(ms []*Manifold, op OpType) (*Manifold, error) {
	if !op.valid() {
		return nil, errInvalidArg("BatchBoolean", "unknown OpType")
	}
	v, err := cManifoldVec(ms)
	if err != nil {
		return nil, err
	}
	defer C.manifold_delete_manifold_vec(v)
	return wrap(C.manifold_batch_boolean(newMem(), v, C.ManifoldOpType(op))), nil
}

// Compose combines manifolds that are assumed not to overlap into one,
// without a Boolean. Overlapping inputs give an invalid result; use Union
// or BatchBoolean for those.
func Compose(ms []*Manifold) (*Manifold, error) {
	v, err := cManifoldVec(ms)
	if err != nil {
		return nil, err
	}
	defer C.manifold_delete_manifold_vec(v)
	return wrap(C.manifold_compose(newMem(), v)), nil
}

// Decompose splits m into its topologically disconnected parts. The caller
// owns every returned handle.
func (m *Manifold) Decompose() ([]*Manifold, error) {
	if err := m.Status(); err != nil {
		return nil, err
	}
	v := C.manifold_decompose(unsafe.Pointer(C.manifold_alloc_manifold_vec()), m.ptr)
	runtime.KeepAlive(m)
	return manifoldsFromVec(v), nil
}

// Split returns (m ∩ cutter, m − cutter), computed together more cheaply
// than two separate Booleans.
func (m *Manifold) Split(cutter *Manifold) (inside, outside *Manifold, err error) {
	if m.closed() || cutter.closed() {
		return nil, nil, ErrClosed
	}
	pair := C.manifold_split(newMem(), newMem(), m.ptr, cutter.ptr)
	runtime.KeepAlive(m)
	runtime.KeepAlive(cutter)
	return wrap(pair.first), wrap(pair.second), nil
}

// SplitByPlane cuts m by the plane {p : dot(p, normal) = offset}. above is
// the part on the side the normal points to, below the rest.
func (m *Manifold) SplitByPlane(normal Vec3, offset float64) (above, below *Manifold, err error) {
	if m.closed() {
		return nil, nil, ErrClosed
	}
	pair := C.manifold_split_by_plane(newMem(), newMem(), m.ptr,
		C.double(normal.X), C.double(normal.Y), C.double(normal.Z), C.double(offset))
	runtime.KeepAlive(m)
	return wrap(pair.first), wrap(pair.second), nil
}

// TrimByPlane keeps only the part of m on the side the normal points to; it
// is the first result of SplitByPlane.
func (m *Manifold) TrimByPlane(normal Vec3, offset float64) (*Manifold, error) {
	return m.derive(func(mem unsafe.Pointer, p *C.ManifoldManifold) *C.ManifoldManifold {
		return C.manifold_trim_by_plane(mem, p, C.double(normal.X), C.double(normal.Y), C.double(normal.Z), C.double(offset))
	})
}

// MinkowskiSum returns the Minkowski sum of m and other. It is eager and can
// be slow for non-convex inputs; attach an ExecutionContext with
// WithContext to observe or cancel it.
func (m *Manifold) MinkowskiSum(other *Manifold) (*Manifold, error) {
	return m.derive2(other, func(mem unsafe.Pointer, a, b *C.ManifoldManifold) *C.ManifoldManifold {
		return C.manifold_minkowski_sum(mem, a, b)
	})
}

// MinkowskiDifference returns the Minkowski difference of m and other.
func (m *Manifold) MinkowskiDifference(other *Manifold) (*Manifold, error) {
	return m.derive2(other, func(mem unsafe.Pointer, a, b *C.ManifoldManifold) *C.ManifoldManifold {
		return C.manifold_minkowski_difference(mem, a, b)
	})
}

// Hull returns the convex hull of m.
func (m *Manifold) Hull() (*Manifold, error) {
	return m.derive(func(mem unsafe.Pointer, p *C.ManifoldManifold) *C.ManifoldManifold {
		return C.manifold_hull(mem, p)
	})
}

// BatchHull returns the convex hull of all of ms together.
func BatchHull(ms []*Manifold) (*Manifold, error) {
	v, err := cManifoldVec(ms)
	if err != nil {
		return nil, err
	}
	defer C.manifold_delete_manifold_vec(v)
	return wrap(C.manifold_batch_hull(newMem(), v)), nil
}

// HullPoints returns the convex hull of a point set. Degenerate input (all
// points coplanar, or fewer than four) is not an error in Manifold: it gives
// a flat, zero-volume result, so check Volume if that matters.
func HullPoints(pts []Vec3) *Manifold {
	cpts := make([]C.ManifoldVec3, len(pts))
	for i, p := range pts {
		cpts[i] = C.ManifoldVec3{x: C.double(p.X), y: C.double(p.Y), z: C.double(p.Z)}
	}
	return wrap(C.manifold_hull_pts(newMem(), (*C.ManifoldVec3)(first(cpts)), C.size_t(len(cpts))))
}

// Slice returns the cross-section of m at the given height, as polygons in
// the XY plane.
func (m *Manifold) Slice(height float64) (Polygons, error) {
	return query(m, func(p *C.ManifoldManifold) Polygons {
		return polygonsFromC(C.manifold_slice(unsafe.Pointer(C.manifold_alloc_polygons()), p, C.double(height)))
	})
}

// Project returns the outline of m projected onto the XY plane.
func (m *Manifold) Project() (Polygons, error) {
	return query(m, func(p *C.ManifoldManifold) Polygons {
		return polygonsFromC(C.manifold_project(unsafe.Pointer(C.manifold_alloc_polygons()), p))
	})
}

// Extrude sweeps polygons in the XY plane up to the given height. slices
// adds intermediate layers (useful with twist); twistDeg rotates the top
// relative to the bottom; scaleTop scales it. Use Vec2{1, 1} for a straight
// prism.
func Extrude(ps Polygons, height float64, slices int, twistDeg float64, scaleTop Vec2) (*Manifold, error) {
	cps := ps.toC()
	defer C.manifold_delete_polygons(cps)
	return checked(C.manifold_extrude(newMem(), cps, C.double(height), C.int(slices),
		C.double(twistDeg), C.double(scaleTop.X), C.double(scaleTop.Y)))
}

// Revolve sweeps polygons in the XY plane around the Y axis (which becomes Z)
// by revolveDeg degrees (360 for a full solid of revolution; larger values
// are clamped). Parts with negative X are clipped off. segments > 2 is the
// number of divisions across revolveDeg, not per full turn; 0 uses the global
// circular defaults scaled to the angle. Input with nothing at X >= 0 returns
// InvalidConstruction.
func Revolve(ps Polygons, segments int, revolveDeg float64) (*Manifold, error) {
	cps := ps.toC()
	defer C.manifold_delete_polygons(cps)
	return checked(C.manifold_revolve(newMem(), cps, C.int(segments), C.double(revolveDeg)))
}

// Warp returns a copy of m with every vertex moved by f. f is called once
// per vertex during this call and must not keep the values it is given. If f
// panics, the panic is recovered and returned as a *PanicError. The result
// must remain a valid manifold (for example, f must not fold the surface
// through itself).
func (m *Manifold) Warp(f func(Vec3) Vec3) (*Manifold, error) {
	if m.closed() {
		return nil, ErrClosed
	}
	if f == nil {
		return nil, errInvalidArg("Warp", "nil function")
	}
	cb := &callback{op: "Warp", warp3: f}
	var p *C.ManifoldManifold
	err := cb.run(func(h C.uintptr_t) { p = cWarp(newMem(), m.ptr, h) })
	runtime.KeepAlive(m)
	r := wrap(p)
	if err != nil {
		r.Close()
		return nil, err
	}
	return r, nil
}

// SetProperties returns a copy of m with numProp extra properties per vertex,
// computed by f. f receives the new property slice to fill, the vertex
// position and the old properties (len = m's NumProp, possibly empty). Both
// slices alias C memory and are valid only during the call.
func (m *Manifold) SetProperties(numProp int, f func(newProp []float64, pos Vec3, oldProp []float64)) (*Manifold, error) {
	if numProp < 0 {
		return nil, errInvalidArg("SetProperties", "negative numProp")
	}
	if f == nil {
		return nil, errInvalidArg("SetProperties", "nil function")
	}
	old, err := m.NumProp()
	if err != nil {
		return nil, err
	}
	cb := &callback{op: "SetProperties", props: f, nNew: numProp, nOld: old}
	var p *C.ManifoldManifold
	err = cb.run(func(h C.uintptr_t) { p = cSetProperties(newMem(), m.ptr, numProp, h) })
	runtime.KeepAlive(m)
	r := wrap(p)
	if err != nil {
		r.Close()
		return nil, err
	}
	return r, nil
}

func levelSet(ec *ExecutionContext, sdf func(Vec3) float64, bounds Box, edgeLength, level, tolerance float64, seq bool) (*Manifold, error) {
	if sdf == nil {
		return nil, errInvalidArg("LevelSet", "nil function")
	}
	if !bounds.IsFinite() {
		return nil, errInvalidArg("LevelSet", "bounds must be finite")
	}
	if !(edgeLength > 0) {
		return nil, errInvalidArg("LevelSet", "edgeLength must be positive")
	}
	var ecPtr *C.ManifoldExecutionContext
	if ec != nil {
		if ec.closed() {
			return nil, ErrClosed
		}
		ecPtr = ec.ptr
	}
	b := C.manifold_box(unsafe.Pointer(C.manifold_alloc_box()),
		C.double(bounds.Min.X), C.double(bounds.Min.Y), C.double(bounds.Min.Z),
		C.double(bounds.Max.X), C.double(bounds.Max.Y), C.double(bounds.Max.Z))
	defer C.manifold_delete_box(b)

	cb := &callback{op: "LevelSet", sdf: sdf}
	var p *C.ManifoldManifold
	err := cb.run(func(h C.uintptr_t) {
		p = cLevelSet(newMem(), ecPtr, b, edgeLength, level, tolerance, seq, h)
	})
	runtime.KeepAlive(ec)
	if err != nil {
		C.manifold_delete_manifold(p)
		return nil, err
	}
	return checked(p)
}

// LevelSet builds a manifold from a signed distance function: the surface
// is where sdf equals level, and the inside is where sdf is greater (positive
// inside, as in Manifold). bounds must be finite; edgeLength sets the
// sampling grid; tolerance < 0 lets Manifold choose. sdf may be called from
// several threads at once if Manifold was built with parallelism (this
// repository's build uses MANIFOLD_PAR=OFF); use LevelSetSeq to rule that
// out. Panics in sdf are returned as *PanicError.
func LevelSet(sdf func(Vec3) float64, bounds Box, edgeLength, level, tolerance float64) (*Manifold, error) {
	return levelSet(nil, sdf, bounds, edgeLength, level, tolerance, false)
}

// LevelSetSeq is LevelSet with sdf always called sequentially.
func LevelSetSeq(sdf func(Vec3) float64, bounds Box, edgeLength, level, tolerance float64) (*Manifold, error) {
	return levelSet(nil, sdf, bounds, edgeLength, level, tolerance, true)
}

// SmoothByNormals returns a copy of m with tangents computed from the
// vertex normals stored in properties normalIdx..normalIdx+2. Follow with
// Refine to see the curvature.
func (m *Manifold) SmoothByNormals(normalIdx int) (*Manifold, error) {
	return m.derive(func(mem unsafe.Pointer, p *C.ManifoldManifold) *C.ManifoldManifold {
		return C.manifold_smooth_by_normals(mem, p, C.int(normalIdx))
	})
}

// SmoothOut returns a copy of m with tangents for smooth curvature. Edges
// sharper than minSharpAngle degrees stay sharp, with smoothness
// minSmoothness (0 = crease, 1 = fully smooth). Follow with Refine.
func (m *Manifold) SmoothOut(minSharpAngle, minSmoothness float64) (*Manifold, error) {
	return m.derive(func(mem unsafe.Pointer, p *C.ManifoldManifold) *C.ManifoldManifold {
		return C.manifold_smooth_out(mem, p, C.double(minSharpAngle), C.double(minSmoothness))
	})
}

// Refine splits every edge into n pieces (n² triangles per triangle),
// following any tangents.
func (m *Manifold) Refine(n int) (*Manifold, error) {
	return m.derive(func(mem unsafe.Pointer, p *C.ManifoldManifold) *C.ManifoldManifold {
		return C.manifold_refine(mem, p, C.int(n))
	})
}

// RefineToLength refines until no edge is longer than length.
func (m *Manifold) RefineToLength(length float64) (*Manifold, error) {
	return m.derive(func(mem unsafe.Pointer, p *C.ManifoldManifold) *C.ManifoldManifold {
		return C.manifold_refine_to_length(mem, p, C.double(length))
	})
}

// RefineToTolerance refines until the mesh is within tolerance of the smooth
// surface its tangents define.
func (m *Manifold) RefineToTolerance(tolerance float64) (*Manifold, error) {
	return m.derive(func(mem unsafe.Pointer, p *C.ManifoldManifold) *C.ManifoldManifold {
		return C.manifold_refine_to_tolerance(mem, p, C.double(tolerance))
	})
}

// SetTolerance returns a copy of m with a new tolerance. Increasing it may
// simplify the mesh.
func (m *Manifold) SetTolerance(tolerance float64) (*Manifold, error) {
	return m.derive(func(mem unsafe.Pointer, p *C.ManifoldManifold) *C.ManifoldManifold {
		return C.manifold_set_tolerance(mem, p, C.double(tolerance))
	})
}

// Simplify returns a copy of m with edges shorter than tolerance collapsed
// where this keeps the shape within tolerance. 0 uses m's own tolerance.
func (m *Manifold) Simplify(tolerance float64) (*Manifold, error) {
	return m.derive(func(mem unsafe.Pointer, p *C.ManifoldManifold) *C.ManifoldManifold {
		return C.manifold_simplify(mem, p, C.double(tolerance))
	})
}

// CalculateCurvature returns a copy of m with Gaussian and mean curvature
// stored as vertex properties at the given indices (-1 to skip one).
func (m *Manifold) CalculateCurvature(gaussianIdx, meanIdx int) (*Manifold, error) {
	return m.derive(func(mem unsafe.Pointer, p *C.ManifoldManifold) *C.ManifoldManifold {
		return C.manifold_calculate_curvature(mem, p, C.int(gaussianIdx), C.int(meanIdx))
	})
}

// CalculateNormals returns a copy of m with vertex normals stored in
// properties normalIdx..normalIdx+2. Edges sharper than minSharpAngle degrees
// get split normals.
func (m *Manifold) CalculateNormals(normalIdx int, minSharpAngle float64) (*Manifold, error) {
	return m.derive(func(mem unsafe.Pointer, p *C.ManifoldManifold) *C.ManifoldManifold {
		return C.manifold_calculate_normals(mem, p, C.int(normalIdx), C.double(minSharpAngle))
	})
}

// MinGap returns the smallest distance between m and other, if it is below
// searchLength; otherwise searchLength.
func (m *Manifold) MinGap(other *Manifold, searchLength float64) (float64, error) {
	if other.closed() {
		return 0, ErrClosed
	}
	if err := other.Status(); err != nil {
		return 0, err
	}
	g, err := query(m, func(p *C.ManifoldManifold) float64 {
		return float64(C.manifold_min_gap(p, other.ptr, C.double(searchLength)))
	})
	runtime.KeepAlive(other)
	return g, err
}

// RayHit is one intersection of a ray segment with a manifold's surface.
type RayHit struct {
	// FaceID is the index of the triangle hit.
	FaceID uint64
	// Distance is the parametric position along the segment, in [0, 1].
	Distance float64
	Position Vec3
	// Normal is the geometric normal of the face hit.
	Normal Vec3
}

// RayCast returns every intersection of the segment from origin to end with
// m's surface.
func (m *Manifold) RayCast(origin, end Vec3) ([]RayHit, error) {
	return query(m, func(p *C.ManifoldManifold) []RayHit {
		v := C.manifold_ray_cast(unsafe.Pointer(C.manifold_alloc_ray_hit_vec()), p,
			C.double(origin.X), C.double(origin.Y), C.double(origin.Z),
			C.double(end.X), C.double(end.Y), C.double(end.Z))
		defer C.manifold_delete_ray_hit_vec(v)
		n := int(C.manifold_ray_hit_vec_length(v))
		hits := make([]RayHit, n)
		for i := range hits {
			h := C.manifold_ray_hit_vec_get(v, C.size_t(i))
			hits[i] = RayHit{
				FaceID:   uint64(h.face_id),
				Distance: float64(h.distance),
				Position: vec3FromC(h.position),
				Normal:   vec3FromC(h.normal),
			}
		}
		return hits
	})
}
