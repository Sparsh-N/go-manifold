package manifold

import (
	"errors"
	"testing"
)

func TestMeshGLRoundTrip(t *testing.T) {
	src := own(t)(own(t)(Sphere(1, 24)).Union(cube(t)))
	want := volume(t, src)

	mesh := must[*MeshGL](t)(src.MeshGL())
	if mesh.NumRun() == 0 || len(mesh.RunIndex) != mesh.NumRun()+1 || len(mesh.FaceID) != mesh.NumTri() {
		t.Fatalf("mesh metadata: runs=%d runIndex=%d faceID=%d tris=%d",
			mesh.NumRun(), len(mesh.RunIndex), len(mesh.FaceID), mesh.NumTri())
	}
	back := own(t)(OfMeshGL(mesh))
	if v := volume(t, back); !near(v, want, 1e-5*want) {
		t.Errorf("OfMeshGL volume = %v, want %v", v, want)
	}

	mesh64 := must[*MeshGL64](t)(src.MeshGL64())
	if mesh64.NumTri() != mesh.NumTri() || mesh64.NumProp != 3 {
		t.Errorf("MeshGL64: %d tris (MeshGL %d), NumProp %d", mesh64.NumTri(), mesh.NumTri(), mesh64.NumProp)
	}
	back64 := own(t)(OfMeshGL64(mesh64))
	if v := volume(t, back64); !near(v, want, 1e-12*want) {
		t.Errorf("OfMeshGL64 volume = %v, want %v (double precision is lossless)", v, want)
	}
}

func TestMeshGLWithNormals(t *testing.T) {
	m := own(t)(own(t)(Sphere(1, 24)).CalculateNormals(0, 60))
	mesh := must[*MeshGL](t)(m.MeshGLWithNormals(0))
	if mesh.NumProp != 6 {
		t.Fatalf("NumProp = %d, want 6 (position + normal)", mesh.NumProp)
	}
	if mesh.NumRun() == 0 || !mesh.HasNormals(0) {
		t.Errorf("run 0 should report HasNormals; flags = %v", mesh.RunFlags)
	}
	for v := range mesh.NumVert() {
		p := mesh.VertProperties[6*v:]
		n := float64(p[3])*float64(p[3]) + float64(p[4])*float64(p[4]) + float64(p[5])*float64(p[5])
		if !near(n, 1, 1e-4) {
			t.Fatalf("vertex %d normal length² = %v", v, n)
		}
	}
	m64 := must[*MeshGL64](t)(m.MeshGL64WithNormals(0))
	if m64.NumProp != 6 || !m64.HasNormals(0) || m64.Backside(0) {
		t.Errorf("MeshGL64WithNormals: NumProp %d, flags %v", m64.NumProp, m64.RunFlags)
	}
	if mesh.HasNormals(-1) || mesh.HasNormals(1000) || mesh.Backside(1000) {
		t.Error("out-of-range run flags must be false")
	}
}

// unweld gives every triangle its own three vertices, the way many exporters
// write meshes. The result is not manifold until merged.
func unweld(m *MeshGL) *MeshGL {
	out := &MeshGL{NumProp: m.NumProp}
	for i, v := range m.TriVerts {
		out.VertProperties = append(out.VertProperties, m.VertProperties[int(v)*m.NumProp:int(v+1)*m.NumProp]...)
		out.TriVerts = append(out.TriVerts, uint32(i))
	}
	return out
}

func TestMeshGLMerge(t *testing.T) {
	soup := unweld(must[*MeshGL](t)(cube(t).MeshGL()))
	if _, err := OfMeshGL(soup); !errors.Is(err, NotManifold) {
		t.Fatalf("unwelded cube: err = %v, want NotManifold", err)
	}
	merged := must[*MeshGL](t)(soup.Merge())
	if len(merged.MergeFromVert) == 0 {
		t.Fatal("Merge added no merge vectors")
	}
	if v := volume(t, own(t)(OfMeshGL(merged))); !near(v, 1, 1e-6) {
		t.Errorf("merged cube volume = %v", v)
	}

	soup64 := &MeshGL64{NumProp: 3}
	for _, p := range soup.VertProperties {
		soup64.VertProperties = append(soup64.VertProperties, float64(p))
	}
	for _, i := range soup.TriVerts {
		soup64.TriVerts = append(soup64.TriVerts, uint64(i))
	}
	merged64 := must[*MeshGL64](t)(soup64.Merge())
	if v := volume(t, own(t)(OfMeshGL64(merged64))); !near(v, 1, 1e-9) {
		t.Errorf("merged MeshGL64 cube volume = %v", v)
	}
}

func TestMeshGLValidation(t *testing.T) {
	good := must[*MeshGL](t)(cube(t).MeshGL())
	bad := []struct {
		name string
		mut  func(m *MeshGL)
	}{
		{"zero NumProp", func(m *MeshGL) { m.NumProp = 0 }},
		{"ragged VertProperties", func(m *MeshGL) { m.VertProperties = m.VertProperties[:len(m.VertProperties)-1] }},
		{"ragged TriVerts", func(m *MeshGL) { m.TriVerts = m.TriVerts[:len(m.TriVerts)-1] }},
		{"merge length mismatch", func(m *MeshGL) { m.MergeFromVert = []uint32{0}; m.MergeToVert = nil }},
		{"short tangents", func(m *MeshGL) { m.HalfedgeTangent = make([]float32, 3) }},
	}
	base := liveHandles.Load()
	for _, tc := range bad {
		m := *good
		tc.mut(&m)
		if _, err := OfMeshGL(&m); !errors.Is(err, ErrInvalidArgument) {
			t.Errorf("%s: err = %v, want ErrInvalidArgument", tc.name, err)
		}
	}
	if _, err := OfMeshGL(nil); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("nil mesh: %v", err)
	}
	if _, err := OfMeshGL64(&MeshGL64{NumProp: 3, TriVerts: []uint64{0, 1}}); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("ragged MeshGL64: %v", err)
	}
	if got := liveHandles.Load(); got != base {
		t.Errorf("rejected meshes leaked %d handles", got-base)
	}

	// Lengths are fine but the topology is not: Manifold reports a status.
	tri := &MeshGL{NumProp: 3, VertProperties: []float32{0, 0, 0, 1, 0, 0, 0, 1, 0}, TriVerts: []uint32{0, 1, 2}}
	if _, err := OfMeshGL(tri); !errors.Is(err, NotManifold) {
		t.Errorf("single triangle: err = %v, want NotManifold", err)
	}
	// Manifold checks indices before using them (after its cheaper size
	// checks, so the mesh must otherwise be big enough).
	oob := *good
	oob.TriVerts = append([]uint32(nil), good.TriVerts...)
	oob.TriVerts[4] = 999
	if _, err := OfMeshGL(&oob); !errors.Is(err, VertexIndexOutOfBounds) {
		t.Errorf("index out of range: err = %v, want VertexIndexOutOfBounds", err)
	}
	if _, err := OfMeshGL(&MeshGL{NumProp: 2, VertProperties: []float32{0, 0}, TriVerts: nil}); !errors.Is(err, MissingPositionProperties) {
		t.Errorf("NumProp 2: err = %v, want MissingPositionProperties", err)
	}
}

func TestSmoothMesh(t *testing.T) {
	tetMesh := must[*MeshGL](t)(own(t)(Tetrahedron(), nil).MeshGL())
	s := own(t)(Smooth(tetMesh, nil))
	r := own(t)(s.Refine(4))
	if v := volume(t, r); !(v > 8.0/3) {
		t.Errorf("smoothed volume = %v, want > 8/3", v)
	}
	sharp := own(t)(Smooth(tetMesh, []Smoothness{{Halfedge: 0, Smoothness: 0}, {Halfedge: 3, Smoothness: 0}}))
	if err := own(t)(sharp.Refine(4)).Status(); err != nil {
		t.Error(err)
	}
	if _, err := Smooth(tetMesh, []Smoothness{{Halfedge: 12, Smoothness: 0}}); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("out-of-range halfedge: %v", err)
	}
	withTangents := must[*MeshGL](t)(s.MeshGL())
	if len(withTangents.HalfedgeTangent) == 0 {
		t.Fatal("smoothed mesh has no tangents")
	}
	if _, err := Smooth(withTangents, nil); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("Smooth on mesh with tangents: %v", err)
	}
	// A mesh with tangents goes through OfMeshGL instead, keeping its curvature.
	again := own(t)(OfMeshGL(withTangents))
	if v, want := volume(t, own(t)(again.Refine(4))), volume(t, r); !near(v, want, 1e-4) {
		t.Errorf("tangents round trip: refined volume %v, want %v", v, want)
	}

	tet64 := must[*MeshGL64](t)(own(t)(Tetrahedron(), nil).MeshGL64())
	if err := own(t)(Smooth64(tet64, nil)).Status(); err != nil {
		t.Error(err)
	}
}

func TestTriangulate(t *testing.T) {
	square := Polygons{{{0, 0}, {4, 0}, {4, 4}, {0, 4}}}
	tris := Triangulate(square, -1)
	if len(tris) != 2 {
		t.Fatalf("square: %d triangles", len(tris))
	}
	withHole := Polygons{{{0, 0}, {4, 0}, {4, 4}, {0, 4}}, {{1, 1}, {1, 3}, {3, 3}, {3, 1}}}
	tris = Triangulate(withHole, -1)
	if len(tris) != 8 {
		t.Fatalf("square with hole: %d triangles, want 8", len(tris))
	}
	var pts []Vec2
	for _, p := range withHole {
		pts = append(pts, p...)
	}
	var area float64
	for _, tr := range tris {
		for _, i := range tr {
			if i < 0 || i >= len(pts) {
				t.Fatalf("index %d out of range", i)
			}
		}
		a, b, c := pts[tr[0]], pts[tr[1]], pts[tr[2]]
		area += ((b.X-a.X)*(c.Y-a.Y) - (c.X-a.X)*(b.Y-a.Y)) / 2
	}
	if !near(area, 12, 1e-12) {
		t.Errorf("triangulated area = %v, want 12 (CCW)", area)
	}
	if got := Triangulate(nil, -1); got != nil {
		t.Errorf("empty input: %v", got)
	}
}
