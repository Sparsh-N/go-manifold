package manifold

/*
#include <manifold/manifoldc.h>
*/
import "C"

import (
	"runtime"
	"unsafe"
)

// MeshGL is Manifold's single-precision indexed mesh, copied into Go memory.
// It mirrors manifold::MeshGL; see Manifold's documentation for the meaning
// of the optional fields. Positions are the first three properties of each
// vertex.
type MeshGL struct {
	// NumProp is the number of float32s per vertex; at least 3 (x, y, z).
	NumProp int
	// VertProperties holds NumVert()*NumProp values, vertex by vertex.
	VertProperties []float32
	// TriVerts holds 3 vertex indices per triangle, counter-clockwise from
	// outside.
	TriVerts []uint32
	// MergeFromVert and MergeToVert (same length) map duplicated vertices,
	// split along property seams, back to one position.
	MergeFromVert, MergeToVert []uint32
	// RunIndex marks where each run of triangles starts in TriVerts (with a
	// final entry equal to len(TriVerts)); RunOriginalID is each run's
	// original mesh ID.
	RunIndex      []uint32
	RunOriginalID []uint32
	// RunTransform holds a 3x4 column-major transform per run. Output only.
	RunTransform []float32
	// RunFlags holds flag bits per run (see Backside, HasNormals). Output only.
	RunFlags []uint8
	// FaceID is the source face of each triangle. Output only.
	FaceID []uint32
	// HalfedgeTangent holds 4 floats per halfedge (3 per triangle).
	HalfedgeTangent []float32
	// Tolerance is the mesh tolerance. Output only.
	Tolerance float32
}

// MeshGL64 is the double-precision variant of MeshGL, with 64-bit indices.
type MeshGL64 struct {
	NumProp                    int
	VertProperties             []float64
	TriVerts                   []uint64
	MergeFromVert, MergeToVert []uint64
	RunIndex                   []uint64
	RunOriginalID              []uint32
	RunTransform               []float64
	RunFlags                   []uint8
	FaceID                     []uint64
	HalfedgeTangent            []float64
	Tolerance                  float64
}

// The "Output only" fields above (RunTransform, RunFlags, FaceID, Tolerance)
// are filled when a mesh is extracted, but manifoldc's mesh constructors
// (manifold_meshgl_w_options and the 64-bit variant) have no parameters for
// them, so OfMeshGL ignores them. That is a limit of the C API, not of Manifold.

// NumVert returns the number of vertices.
func (m *MeshGL) NumVert() int { return numVert(len(m.VertProperties), m.NumProp) }

// NumTri returns the number of triangles.
func (m *MeshGL) NumTri() int { return len(m.TriVerts) / 3 }

// NumRun returns the number of triangle runs.
func (m *MeshGL) NumRun() int { return len(m.RunOriginalID) }

// Backside reports whether run's triangles were inverted relative to their
// original mesh (flag bit 0, as in manifold::MeshGL::Backside).
func (m *MeshGL) Backside(run int) bool { return runFlag(m.RunFlags, run, 1) }

// HasNormals reports whether properties 3..5 of run's vertices hold world-frame
// normals (flag bit 1, as in manifold::MeshGL::HasNormals).
func (m *MeshGL) HasNormals(run int) bool { return runFlag(m.RunFlags, run, 2) }

// NumVert returns the number of vertices.
func (m *MeshGL64) NumVert() int { return numVert(len(m.VertProperties), m.NumProp) }

// NumTri returns the number of triangles.
func (m *MeshGL64) NumTri() int { return len(m.TriVerts) / 3 }

// NumRun returns the number of triangle runs.
func (m *MeshGL64) NumRun() int { return len(m.RunOriginalID) }

// Backside: see MeshGL.Backside.
func (m *MeshGL64) Backside(run int) bool { return runFlag(m.RunFlags, run, 1) }

// HasNormals: see MeshGL.HasNormals.
func (m *MeshGL64) HasNormals(run int) bool { return runFlag(m.RunFlags, run, 2) }

func numVert(n, numProp int) int {
	if numProp <= 0 {
		return 0
	}
	return n / numProp
}

func runFlag(flags []uint8, run int, bit uint8) bool {
	return run >= 0 && run < len(flags) && flags[run]&bit != 0
}

// copyOut allocates n elements in Go and lets fill memcpy into them with one
// cgo call. Passing the Go buffer is allowed because it holds no Go pointers
// and C does not keep it.
func copyOut[T any](n C.size_t, fill func(mem unsafe.Pointer)) []T {
	if n == 0 {
		return nil
	}
	out := make([]T, int(n))
	fill(unsafe.Pointer(&out[0]))
	return out
}

// first returns a pointer to s[0] for passing to C, or nil for an empty slice.
func first[T any](s []T) unsafe.Pointer {
	if len(s) == 0 {
		return nil
	}
	return unsafe.Pointer(&s[0])
}

// pinFirst is first for pointers stored inside a struct passed to C. Such
// pointers must be pinned (cgo pointer rules), and are unpinned by the caller.
func pinFirst[T any](p *runtime.Pinner, s []T) unsafe.Pointer {
	if len(s) == 0 {
		return nil
	}
	p.Pin(&s[0])
	return unsafe.Pointer(&s[0])
}

func meshGLFromC(gl *C.ManifoldMeshGL) *MeshGL {
	defer C.manifold_delete_meshgl(gl)
	return &MeshGL{
		NumProp: int(C.manifold_meshgl_num_prop(gl)),
		VertProperties: copyOut[float32](C.manifold_meshgl_vert_properties_length(gl),
			func(mem unsafe.Pointer) { C.manifold_meshgl_vert_properties(mem, gl) }),
		TriVerts: copyOut[uint32](C.manifold_meshgl_tri_length(gl),
			func(mem unsafe.Pointer) { C.manifold_meshgl_tri_verts(mem, gl) }),
		MergeFromVert: copyOut[uint32](C.manifold_meshgl_merge_length(gl),
			func(mem unsafe.Pointer) { C.manifold_meshgl_merge_from_vert(mem, gl) }),
		MergeToVert: copyOut[uint32](C.manifold_meshgl_merge_length(gl),
			func(mem unsafe.Pointer) { C.manifold_meshgl_merge_to_vert(mem, gl) }),
		RunIndex: copyOut[uint32](C.manifold_meshgl_run_index_length(gl),
			func(mem unsafe.Pointer) { C.manifold_meshgl_run_index(mem, gl) }),
		RunOriginalID: copyOut[uint32](C.manifold_meshgl_run_original_id_length(gl),
			func(mem unsafe.Pointer) { C.manifold_meshgl_run_original_id(mem, gl) }),
		RunTransform: copyOut[float32](C.manifold_meshgl_run_transform_length(gl),
			func(mem unsafe.Pointer) { C.manifold_meshgl_run_transform(mem, gl) }),
		RunFlags: copyOut[uint8](C.manifold_meshgl_run_flags_length(gl),
			func(mem unsafe.Pointer) { C.manifold_meshgl_run_flags(mem, gl) }),
		FaceID: copyOut[uint32](C.manifold_meshgl_face_id_length(gl),
			func(mem unsafe.Pointer) { C.manifold_meshgl_face_id(mem, gl) }),
		HalfedgeTangent: copyOut[float32](C.manifold_meshgl_tangent_length(gl),
			func(mem unsafe.Pointer) { C.manifold_meshgl_halfedge_tangent(mem, gl) }),
		Tolerance: float32(C.manifold_meshgl_tolerance(gl)),
	}
}

func meshGL64FromC(gl *C.ManifoldMeshGL64) *MeshGL64 {
	defer C.manifold_delete_meshgl64(gl)
	return &MeshGL64{
		NumProp: int(C.manifold_meshgl64_num_prop(gl)),
		VertProperties: copyOut[float64](C.manifold_meshgl64_vert_properties_length(gl),
			func(mem unsafe.Pointer) { C.manifold_meshgl64_vert_properties(mem, gl) }),
		TriVerts: copyOut[uint64](C.manifold_meshgl64_tri_length(gl),
			func(mem unsafe.Pointer) { C.manifold_meshgl64_tri_verts(mem, gl) }),
		MergeFromVert: copyOut[uint64](C.manifold_meshgl64_merge_length(gl),
			func(mem unsafe.Pointer) { C.manifold_meshgl64_merge_from_vert(mem, gl) }),
		MergeToVert: copyOut[uint64](C.manifold_meshgl64_merge_length(gl),
			func(mem unsafe.Pointer) { C.manifold_meshgl64_merge_to_vert(mem, gl) }),
		RunIndex: copyOut[uint64](C.manifold_meshgl64_run_index_length(gl),
			func(mem unsafe.Pointer) { C.manifold_meshgl64_run_index(mem, gl) }),
		RunOriginalID: copyOut[uint32](C.manifold_meshgl64_run_original_id_length(gl),
			func(mem unsafe.Pointer) { C.manifold_meshgl64_run_original_id(mem, gl) }),
		RunTransform: copyOut[float64](C.manifold_meshgl64_run_transform_length(gl),
			func(mem unsafe.Pointer) { C.manifold_meshgl64_run_transform(mem, gl) }),
		RunFlags: copyOut[uint8](C.manifold_meshgl64_run_flags_length(gl),
			func(mem unsafe.Pointer) { C.manifold_meshgl64_run_flags(mem, gl) }),
		FaceID: copyOut[uint64](C.manifold_meshgl64_face_id_length(gl),
			func(mem unsafe.Pointer) { C.manifold_meshgl64_face_id(mem, gl) }),
		HalfedgeTangent: copyOut[float64](C.manifold_meshgl64_tangent_length(gl),
			func(mem unsafe.Pointer) { C.manifold_meshgl64_halfedge_tangent(mem, gl) }),
		Tolerance: float64(C.manifold_meshgl64_tolerance(gl)),
	}
}

// validateMesh checks the length invariants manifoldc relies on but does not
// check: it reads n_verts*n_props, n_tris*3, n_tris*12 and merge-length
// elements through raw pointers, so a short Go slice would be an out-of-bounds
// read in C. Index ranges and topology are left to Manifold, which reports
// them as status errors.
func validateMesh(op string, numProp, nProps, nTri, nFrom, nTo, nTangent int) error {
	switch {
	case numProp <= 0:
		return errInvalidArg(op, "NumProp must be positive")
	case nProps%numProp != 0:
		return errInvalidArg(op, "len(VertProperties) is not a multiple of NumProp")
	case nTri%3 != 0:
		return errInvalidArg(op, "len(TriVerts) is not a multiple of 3")
	case nFrom != nTo:
		return errInvalidArg(op, "MergeFromVert and MergeToVert differ in length")
	case nTangent != 0 && nTangent != 4*nTri:
		return errInvalidArg(op, "len(HalfedgeTangent) must be 0 or 4*len(TriVerts)")
	}
	return nil
}

// toC builds a C MeshGL. The caller must free it with manifold_delete_meshgl.
func (m *MeshGL) toC(op string) (*C.ManifoldMeshGL, error) {
	if m == nil {
		return nil, errInvalidArg(op, "nil mesh")
	}
	if err := validateMesh(op, m.NumProp, len(m.VertProperties), len(m.TriVerts),
		len(m.MergeFromVert), len(m.MergeToVert), len(m.HalfedgeTangent)); err != nil {
		return nil, err
	}
	var pin runtime.Pinner
	defer pin.Unpin()
	opts := C.ManifoldMeshGLOptions{
		run_indices:             (*C.uint32_t)(pinFirst(&pin, m.RunIndex)),
		run_indices_length:      C.size_t(len(m.RunIndex)),
		run_original_ids:        (*C.uint32_t)(pinFirst(&pin, m.RunOriginalID)),
		run_original_ids_length: C.size_t(len(m.RunOriginalID)),
		merge_from_vert:         (*C.uint32_t)(pinFirst(&pin, m.MergeFromVert)),
		merge_to_vert:           (*C.uint32_t)(pinFirst(&pin, m.MergeToVert)),
		merge_verts_length:      C.size_t(len(m.MergeFromVert)),
		halfedge_tangents:       (*C.float)(pinFirst(&pin, m.HalfedgeTangent)),
	}
	gl := C.manifold_meshgl_w_options(unsafe.Pointer(C.manifold_alloc_meshgl()),
		(*C.float)(first(m.VertProperties)), C.size_t(m.NumVert()), C.size_t(m.NumProp),
		(*C.uint32_t)(first(m.TriVerts)), C.size_t(m.NumTri()), &opts)
	runtime.KeepAlive(m)
	return gl, nil
}

// toC builds a C MeshGL64. The caller must free it with manifold_delete_meshgl64.
func (m *MeshGL64) toC(op string) (*C.ManifoldMeshGL64, error) {
	if m == nil {
		return nil, errInvalidArg(op, "nil mesh")
	}
	if err := validateMesh(op, m.NumProp, len(m.VertProperties), len(m.TriVerts),
		len(m.MergeFromVert), len(m.MergeToVert), len(m.HalfedgeTangent)); err != nil {
		return nil, err
	}
	var pin runtime.Pinner
	defer pin.Unpin()
	opts := C.ManifoldMeshGL64Options{
		run_indices:             (*C.uint64_t)(pinFirst(&pin, m.RunIndex)),
		run_indices_length:      C.size_t(len(m.RunIndex)),
		run_original_ids:        (*C.uint32_t)(pinFirst(&pin, m.RunOriginalID)),
		run_original_ids_length: C.size_t(len(m.RunOriginalID)),
		merge_from_vert:         (*C.uint64_t)(pinFirst(&pin, m.MergeFromVert)),
		merge_to_vert:           (*C.uint64_t)(pinFirst(&pin, m.MergeToVert)),
		merge_verts_length:      C.size_t(len(m.MergeFromVert)),
		halfedge_tangents:       (*C.double)(pinFirst(&pin, m.HalfedgeTangent)),
	}
	gl := C.manifold_meshgl64_w_options(unsafe.Pointer(C.manifold_alloc_meshgl64()),
		(*C.double)(first(m.VertProperties)), C.size_t(m.NumVert()), C.size_t(m.NumProp),
		(*C.uint64_t)(first(m.TriVerts)), C.size_t(m.NumTri()), &opts)
	runtime.KeepAlive(m)
	return gl, nil
}

// Merge returns a copy of m with MergeFromVert/MergeToVert filled in for
// vertices that share a position but were split by properties, which
// OfMeshGL needs to build a manifold from meshes exported by other tools
// (manifold_meshgl_merge). Only the fields OfMeshGL accepts are carried
// through (see the note on output-only fields).
func (m *MeshGL) Merge() (*MeshGL, error) {
	gl, err := m.toC("MeshGL.Merge")
	if err != nil {
		return nil, err
	}
	defer C.manifold_delete_meshgl(gl)
	return meshGLFromC(C.manifold_meshgl_merge(unsafe.Pointer(C.manifold_alloc_meshgl()), gl)), nil
}

// Merge: see MeshGL.Merge.
func (m *MeshGL64) Merge() (*MeshGL64, error) {
	gl, err := m.toC("MeshGL64.Merge")
	if err != nil {
		return nil, err
	}
	defer C.manifold_delete_meshgl64(gl)
	return meshGL64FromC(C.manifold_meshgl64_merge(unsafe.Pointer(C.manifold_alloc_meshgl64()), gl)), nil
}

// MeshGL evaluates m and copies its mesh into Go. Each array is copied with a
// single cgo call (manifoldc memcpys into the Go buffer), so the cgo cost is
// constant per array rather than per vertex.
func (m *Manifold) MeshGL() (*MeshGL, error) {
	return query(m, func(p *C.ManifoldManifold) *MeshGL {
		return meshGLFromC(C.manifold_get_meshgl(unsafe.Pointer(C.manifold_alloc_meshgl()), p))
	})
}

// MeshGLWithNormals is MeshGL with vertex normals in properties
// normalIdx..normalIdx+2 (as set by CalculateNormals).
func (m *Manifold) MeshGLWithNormals(normalIdx int) (*MeshGL, error) {
	return query(m, func(p *C.ManifoldManifold) *MeshGL {
		return meshGLFromC(C.manifold_get_meshgl_w_normals(unsafe.Pointer(C.manifold_alloc_meshgl()), p, C.int32_t(normalIdx)))
	})
}

// MeshGL64 is the double-precision variant of MeshGL.
func (m *Manifold) MeshGL64() (*MeshGL64, error) {
	return query(m, func(p *C.ManifoldManifold) *MeshGL64 {
		return meshGL64FromC(C.manifold_get_meshgl64(unsafe.Pointer(C.manifold_alloc_meshgl64()), p))
	})
}

// MeshGL64WithNormals is the double-precision variant of MeshGLWithNormals.
func (m *Manifold) MeshGL64WithNormals(normalIdx int) (*MeshGL64, error) {
	return query(m, func(p *C.ManifoldManifold) *MeshGL64 {
		return meshGL64FromC(C.manifold_get_meshgl64_w_normals(unsafe.Pointer(C.manifold_alloc_meshgl64()), p, C.int32_t(normalIdx)))
	})
}

// OfMeshGL builds a manifold from a mesh. The mesh must be a closed,
// oriented 2-manifold; otherwise the error is a status such as NotManifold.
// Meshes split along property seams need MergeFromVert/MergeToVert (see
// MeshGL.Merge).
func OfMeshGL(mesh *MeshGL) (*Manifold, error) {
	gl, err := mesh.toC("OfMeshGL")
	if err != nil {
		return nil, err
	}
	defer C.manifold_delete_meshgl(gl)
	return checked(C.manifold_of_meshgl(newMem(), gl))
}

// OfMeshGL64 is the double-precision variant of OfMeshGL.
func OfMeshGL64(mesh *MeshGL64) (*Manifold, error) {
	gl, err := mesh.toC("OfMeshGL64")
	if err != nil {
		return nil, err
	}
	defer C.manifold_delete_meshgl64(gl)
	return checked(C.manifold_of_meshgl64(newMem(), gl))
}

// Smoothness marks a halfedge as sharpened for Smooth. Halfedge is
// 3*triangle + k, where k = 0, 1, 2 is the edge from vertex k to k+1.
// Smoothness 0 is a sharp crease; 1 (the default for unlisted edges) is fully
// smooth.
type Smoothness struct {
	Halfedge   int
	Smoothness float64
}

func smoothArgs(op string, nTriVerts, nTangent int, sharpened []Smoothness) ([]C.size_t, []C.double, error) {
	if nTangent != 0 {
		return nil, nil, errInvalidArg(op, "mesh already has HalfedgeTangent; use OfMeshGL instead")
	}
	edges := make([]C.size_t, len(sharpened))
	values := make([]C.double, len(sharpened))
	for i, s := range sharpened {
		if s.Halfedge < 0 || s.Halfedge >= nTriVerts {
			return nil, nil, errInvalidArg(op, "halfedge index out of range")
		}
		edges[i], values[i] = C.size_t(s.Halfedge), C.double(s.Smoothness)
	}
	return edges, values, nil
}

// Smooth builds a manifold from mesh with tangents computed for smooth
// curvature; follow it with Refine to make the curvature visible. The mesh
// must not already have HalfedgeTangent.
func Smooth(mesh *MeshGL, sharpened []Smoothness) (*Manifold, error) {
	return smoothMeshGL(nil, mesh, sharpened)
}

// Smooth64 is the double-precision variant of Smooth.
func Smooth64(mesh *MeshGL64, sharpened []Smoothness) (*Manifold, error) {
	return smoothMeshGL64(nil, mesh, sharpened)
}

func smoothMeshGL(ec *ExecutionContext, mesh *MeshGL, sharpened []Smoothness) (*Manifold, error) {
	gl, err := mesh.toC("Smooth")
	if err != nil {
		return nil, err
	}
	defer C.manifold_delete_meshgl(gl)
	edges, values, err := smoothArgs("Smooth", len(mesh.TriVerts), len(mesh.HalfedgeTangent), sharpened)
	if err != nil {
		return nil, err
	}
	if ec == nil {
		return checked(C.manifold_smooth(newMem(), gl, (*C.size_t)(first(edges)), (*C.double)(first(values)), C.size_t(len(edges))))
	}
	if ec.closed() {
		return nil, ErrClosed
	}
	p := C.manifold_execution_context_smooth(newMem(), ec.ptr, gl, (*C.size_t)(first(edges)), (*C.double)(first(values)), C.size_t(len(edges)))
	runtime.KeepAlive(ec)
	return checked(p)
}

func smoothMeshGL64(ec *ExecutionContext, mesh *MeshGL64, sharpened []Smoothness) (*Manifold, error) {
	gl, err := mesh.toC("Smooth64")
	if err != nil {
		return nil, err
	}
	defer C.manifold_delete_meshgl64(gl)
	edges, values, err := smoothArgs("Smooth64", len(mesh.TriVerts), len(mesh.HalfedgeTangent), sharpened)
	if err != nil {
		return nil, err
	}
	if ec == nil {
		return checked(C.manifold_smooth64(newMem(), gl, (*C.size_t)(first(edges)), (*C.double)(first(values)), C.size_t(len(edges))))
	}
	if ec.closed() {
		return nil, ErrClosed
	}
	p := C.manifold_execution_context_smooth64(newMem(), ec.ptr, gl, (*C.size_t)(first(edges)), (*C.double)(first(values)), C.size_t(len(edges)))
	runtime.KeepAlive(ec)
	return checked(p)
}
