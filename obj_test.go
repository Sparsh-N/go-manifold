package manifold

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestOBJRoundTrip(t *testing.T) {
	src := own(t)(own(t)(Sphere(1, 16)).Difference(cube(t)))
	want := volume(t, src)

	var buf bytes.Buffer
	if err := src.WriteOBJ(&buf); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "\nf ") && !strings.HasPrefix(buf.String(), "f ") {
		t.Fatalf("output has no faces:\n%.200s", buf.String())
	}
	back := own(t)(ReadOBJ(bytes.NewReader(buf.Bytes())))
	if v := volume(t, back); !near(v, want, 1e-9*want) {
		t.Errorf("round-trip volume = %v, want %v", v, want)
	}

	mesh := must[*MeshGL64](t)(ReadMeshGL64OBJ(bytes.NewReader(buf.Bytes())))
	if n, w := mesh.NumTri(), must[int](t)(src.NumTri()); n != w {
		t.Errorf("ReadMeshGL64OBJ: %d triangles, want %d", n, w)
	}
	var buf2 bytes.Buffer
	if err := mesh.WriteOBJ(&buf2); err != nil {
		t.Fatal(err)
	}
	again := own(t)(ReadOBJ(&buf2))
	if v := volume(t, again); !near(v, want, 1e-9*want) {
		t.Errorf("MeshGL64 round-trip volume = %v", v)
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

func TestOBJErrors(t *testing.T) {
	if _, err := ReadOBJ(strings.NewReader("v 0 0 0\nv 1 0 0\nv 0 1 0\nf 1 2 3\n")); !errors.Is(err, NotManifold) {
		t.Errorf("open mesh: err = %v, want NotManifold", err)
	}
	if _, err := ReadOBJ(strings.NewReader("v 0 0 0\x00")); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("NUL byte: err = %v", err)
	}
	if _, err := ReadMeshGL64OBJ(strings.NewReader("\x00")); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("NUL byte (mesh): err = %v", err)
	}
	// Empty input is an empty manifold, not an error (Manifold's behaviour).
	e := own(t)(ReadOBJ(strings.NewReader("")))
	if empty := must[bool](t)(e.IsEmpty()); !empty {
		t.Error("empty OBJ should give an empty manifold")
	}
	if err := cube(t).WriteOBJ(failingWriter{}); err == nil || err.Error() != "disk full" {
		t.Errorf("writer error not returned: %v", err)
	}
	var closed *Manifold
	if err := closed.WriteOBJ(&bytes.Buffer{}); !errors.Is(err, ErrClosed) {
		t.Errorf("closed: %v", err)
	}
}
