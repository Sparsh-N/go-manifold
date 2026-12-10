package manifold

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"strings"
	"testing"
)

func writeSTL(t *testing.T, m *Manifold) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := m.WriteSTL(&buf); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestSTLRoundTrip(t *testing.T) {
	c := cube(t)
	data := writeSTL(t, c)
	if got, want := len(data), 84+12*50; got != want {
		t.Fatalf("binary STL of a cube is %d bytes, want %d", got, want)
	}
	mesh := must[*MeshGL](t)(ReadSTL(bytes.NewReader(data)))
	if mesh.NumVert() != 8 || mesh.NumTri() != 12 {
		t.Fatalf("read back %d verts, %d tris; want shared vertices 8, 12", mesh.NumVert(), mesh.NumTri())
	}
	back := own(t)(OfMeshGL(mesh))
	if v := volume(t, back); !near(v, 1, 1e-6) {
		t.Fatalf("volume after STL round trip = %v, want 1", v)
	}
	if g := must[int](t)(back.Genus()); g != 0 {
		t.Fatalf("genus = %d, want 0", g)
	}

	// A curved, holed solid survives too (float32 positions, so compare loosely).
	s := own(t)(Sphere(0.7, 64))
	d := own(t)(c.Translate(-0.5, -0.5, -0.5))
	holed := own(t)(d.Difference(s))
	back = own(t)(OfMeshGL(must[*MeshGL](t)(ReadSTL(bytes.NewReader(writeSTL(t, holed))))))
	if a, b := volume(t, holed), volume(t, back); !near(a, b, 1e-5) {
		t.Fatalf("volume %v after round trip, want %v", b, a)
	}
	if a, b := must[int](t)(holed.NumTri()), must[int](t)(back.NumTri()); a != b {
		t.Fatalf("%d triangles after round trip, want %d", b, a)
	}
}

func TestSTLNormalsPointOutward(t *testing.T) {
	data := writeSTL(t, own(t)(Cube(2, 2, 2, true)))
	for i := range 12 {
		rec := data[84+50*i:]
		f := func(o int) float64 { return float64(math.Float32frombits(binary.LittleEndian.Uint32(rec[o:]))) }
		n := Vec3{f(0), f(4), f(8)}
		centroid := Vec3{(f(12) + f(24) + f(36)) / 3, (f(16) + f(28) + f(40)) / 3, (f(20) + f(32) + f(44)) / 3}
		if l := math.Sqrt(n.X*n.X + n.Y*n.Y + n.Z*n.Z); !near(l, 1, 1e-6) {
			t.Fatalf("facet %d normal %v is not unit length", i, n)
		}
		if n.X*centroid.X+n.Y*centroid.Y+n.Z*centroid.Z <= 0 {
			t.Fatalf("facet %d normal %v points inward (centroid %v)", i, n, centroid)
		}
	}
}

func TestSTLEmpty(t *testing.T) {
	empty := Empty()
	defer empty.Close()
	data := writeSTL(t, empty)
	if len(data) != 84 {
		t.Fatalf("empty STL is %d bytes, want 84", len(data))
	}
	mesh := must[*MeshGL](t)(ReadSTL(bytes.NewReader(data)))
	if mesh.NumTri() != 0 {
		t.Fatalf("read %d triangles from an empty STL", mesh.NumTri())
	}
}

const asciiTetra = `  solid tetra
facet normal 0 0 0
 outer loop
  vertex 0 0 0
  vertex 0 1 0
  vertex 1 0 0
 endloop
endfacet
facet normal 0 0 0
 outer loop
  vertex 0 0 0
  vertex 1 0 0
  vertex 0 0 1
 endloop
endfacet
facet normal 0 0 0
 outer loop
  vertex 0 0 0
  vertex 0 0 1
  vertex 0 1 0
 endloop
endfacet
facet normal 0 0 0
 outer loop
  vertex 1 0 0
  vertex 0 1 0
  vertex -0 0 1e0
 endloop
endfacet
endsolid tetra
`

func TestSTLReadASCII(t *testing.T) {
	mesh := must[*MeshGL](t)(ReadSTL(strings.NewReader(asciiTetra)))
	if mesh.NumVert() != 4 || mesh.NumTri() != 4 {
		t.Fatalf("got %d verts, %d tris; want 4, 4 (-0 and 0 share a vertex)", mesh.NumVert(), mesh.NumTri())
	}
	m := own(t)(OfMeshGL(mesh))
	if v := volume(t, m); !near(v, 1.0/6, 1e-9) {
		t.Fatalf("volume = %v, want 1/6", v)
	}
}

func TestSTLBinaryStartingWithSolid(t *testing.T) {
	data := writeSTL(t, cube(t))
	copy(data, "solid but actually binary")
	mesh := must[*MeshGL](t)(ReadSTL(bytes.NewReader(data)))
	if mesh.NumTri() != 12 {
		t.Fatalf("got %d triangles, want 12", mesh.NumTri())
	}
}

func TestSTLErrors(t *testing.T) {
	bad := map[string]string{
		"not STL":          "hello world, this is not an STL file at all......................................",
		"truncated vertex": "solid x\nfacet normal 0 0 0\nouter loop\nvertex 0 0",
		"bad coordinate":   "solid x\nouter loop\nvertex 0 zero 0\n",
		"partial triangle": "solid x\nouter loop\nvertex 0 0 0\nvertex 1 0 0\nendloop\nendsolid\n",
	}
	for name, in := range bad {
		if _, err := ReadSTL(strings.NewReader(in)); !errors.Is(err, ErrInvalidArgument) {
			t.Errorf("%s: err = %v, want ErrInvalidArgument", name, err)
		}
	}
	// A binary file whose size does not match its count is rejected, not
	// read out of bounds.
	short := writeSTL(t, cube(t))[:84+11*50]
	if _, err := ReadSTL(bytes.NewReader(short)); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("truncated binary: err = %v, want ErrInvalidArgument", err)
	}

	invalid := map[string]*MeshGL{
		"NumProp 2":        {NumProp: 2, VertProperties: []float32{0, 0}, TriVerts: []uint32{0, 0, 0}},
		"ragged props":     {NumProp: 3, VertProperties: []float32{0, 0, 0, 1}},
		"partial triangle": {NumProp: 3, VertProperties: []float32{0, 0, 0}, TriVerts: []uint32{0, 0}},
		"index range":      {NumProp: 3, VertProperties: []float32{0, 0, 0}, TriVerts: []uint32{0, 0, 1}},
	}
	for name, m := range invalid {
		if err := m.WriteSTL(&bytes.Buffer{}); !errors.Is(err, ErrInvalidArgument) {
			t.Errorf("WriteSTL %s: err = %v, want ErrInvalidArgument", name, err)
		}
	}

	if err := cube(t).WriteSTL(failingWriter{}); err == nil {
		t.Error("WriteSTL to a failing writer returned nil")
	}
	c := must[*Manifold](t)(Cube(1, 1, 1, false))
	c.Close()
	if err := c.WriteSTL(&bytes.Buffer{}); !errors.Is(err, ErrClosed) {
		t.Errorf("WriteSTL on a closed manifold: err = %v, want ErrClosed", err)
	}
}

func TestTriNormalDegenerate(t *testing.T) {
	p := Vec3{1, 2, 3}
	if n := triNormal(p, p, p); n != (Vec3{}) {
		t.Fatalf("degenerate normal = %v, want zero", n)
	}
	if n := triNormal(Vec3{}, Vec3{math.Inf(1), 0, 0}, Vec3{0, 1, 0}); n != (Vec3{}) {
		t.Fatalf("infinite normal = %v, want zero", n)
	}
}
