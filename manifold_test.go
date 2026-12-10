package manifold

import (
	"errors"
	"math"
	"runtime"
	"sync"
	"testing"
	"time"
)

// own(t)(Cube(...)) fails the test on err and closes the Manifold when the
// test ends, so tests leave no live handles behind (the leak tests rely on
// that). It is curried because Go only spreads a multi-value call into a
// call that takes exactly those values.
func own(t testing.TB) func(*Manifold, error) *Manifold {
	return func(m *Manifold, err error) *Manifold {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { m.Close() })
		return m
	}
}

func near(a, b, tol float64) bool { return math.Abs(a-b) <= tol }

func volume(t *testing.T, m *Manifold) float64 {
	t.Helper()
	v, err := m.Volume()
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func bbox(t *testing.T, m *Manifold) Box {
	t.Helper()
	b, err := m.BoundingBox()
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func (v Vec3) arr() [3]float64 { return [3]float64{v.X, v.Y, v.Z} }

func nearVec3(a, b Vec3, tol float64) bool {
	return near(a.X, b.X, tol) && near(a.Y, b.Y, tol) && near(a.Z, b.Z, tol)
}

func assertBox(t *testing.T, got Box, min, max Vec3) {
	t.Helper()
	if !nearVec3(got.Min, min, 1e-9) || !nearVec3(got.Max, max, 1e-9) {
		t.Fatalf("bounding box = %v, want min %v max %v", got, min, max)
	}
}

func TestPrimitives(t *testing.T) {
	const segs = 32
	// Manifold's cylinder is a regular segs-gon prism, so its exact volume is
	// height * (segs/2) * r^2 * sin(2π/segs).
	cylVol := 2 * (segs / 2.0) * math.Sin(2*math.Pi/segs)

	tests := []struct {
		name     string
		make     func() (*Manifold, error)
		vol      float64
		min, max Vec3
	}{
		{"unit cube", func() (*Manifold, error) { return Cube(1, 1, 1, false) }, 1, Vec3{0, 0, 0}, Vec3{1, 1, 1}},
		{"centred box", func() (*Manifold, error) { return Cube(2, 4, 6, true) }, 48, Vec3{-1, -2, -3}, Vec3{1, 2, 3}},
		{"cylinder", func() (*Manifold, error) { return Cylinder(2, 1, 1, segs, false) }, cylVol, Vec3{-1, -1, 0}, Vec3{1, 1, 2}},
		{"centred cylinder", func() (*Manifold, error) { return Cylinder(2, 1, 1, segs, true) }, cylVol, Vec3{-1, -1, -1}, Vec3{1, 1, 1}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m := own(t)(tc.make())
			if v := volume(t, m); !near(v, tc.vol, 1e-9) {
				t.Errorf("volume = %v, want %v", v, tc.vol)
			}
			assertBox(t, bbox(t, m), tc.min, tc.max)
		})
	}
}

func TestSphere(t *testing.T) {
	m := own(t)(Sphere(1, 64))
	// A polyhedron inscribed in the unit sphere: slightly less than 4/3 π.
	want := 4.0 / 3.0 * math.Pi
	if v := volume(t, m); v >= want || v < 0.98*want {
		t.Errorf("volume = %v, want in [0.98, 1) × %v", v, want)
	}
	b := bbox(t, m)
	lo, hi := b.Min.arr(), b.Max.arr()
	for i := range 3 {
		if lo[i] < -1-1e-9 || hi[i] > 1+1e-9 || hi[i] < 0.99 || lo[i] > -0.99 {
			t.Fatalf("bounding box = %v, want within [-1, 1] and touching it", b)
		}
	}
}

func TestInvalidConstruction(t *testing.T) {
	base := liveHandles.Load()
	tests := []struct {
		name string
		make func() (*Manifold, error)
	}{
		{"negative cube", func() (*Manifold, error) { return Cube(-1, 1, 1, false) }},
		{"zero cube", func() (*Manifold, error) { return Cube(0, 0, 0, false) }},
		{"zero-radius sphere", func() (*Manifold, error) { return Sphere(0, 0) }},
		{"zero-height cylinder", func() (*Manifold, error) { return Cylinder(0, 1, 1, 0, false) }},
		{"negative-radius cylinder", func() (*Manifold, error) { return Cylinder(1, -1, 1, 0, false) }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m, err := tc.make()
			if !errors.Is(err, InvalidConstruction) {
				t.Fatalf("err = %v, want InvalidConstruction", err)
			}
			if m != nil {
				t.Fatalf("got non-nil Manifold with error")
			}
		})
	}
	if got := liveHandles.Load(); got != base {
		t.Fatalf("live handles = %d after failed constructions, want %d (leak)", got, base)
	}
	if got := InvalidConstruction.Error(); got != "manifold: invalid construction" {
		t.Errorf("Error() = %q", got)
	}
}

func TestTransforms(t *testing.T) {
	box := own(t)(Cube(2, 1, 1, false))

	moved := own(t)(box.Translate(1, 2, 3))
	assertBox(t, bbox(t, moved), Vec3{1, 2, 3}, Vec3{3, 3, 4})

	// 90° about Z maps (x, y) to (-y, x).
	turned := own(t)(box.Rotate(0, 0, 90))
	assertBox(t, bbox(t, turned), Vec3{-1, 0, 0}, Vec3{0, 2, 1})
	if v := volume(t, turned); !near(v, 2, 1e-9) {
		t.Errorf("rotated volume = %v, want 2", v)
	}

	scaled := own(t)(box.Scale(2, 3, 4))
	assertBox(t, bbox(t, scaled), Vec3{0, 0, 0}, Vec3{4, 3, 4})
	if v := volume(t, scaled); !near(v, 48, 1e-9) {
		t.Errorf("scaled volume = %v, want 48", v)
	}

	// The original is unchanged.
	assertBox(t, bbox(t, box), Vec3{0, 0, 0}, Vec3{2, 1, 1})
}

func TestBooleans(t *testing.T) {
	a := own(t)(Cube(1, 1, 1, false))
	b := own(t)(own(t)(Cube(1, 1, 1, false)).Translate(0.5, 0, 0))

	tests := []struct {
		name     string
		op       func() (*Manifold, error)
		vol      float64
		min, max Vec3
	}{
		{"union", func() (*Manifold, error) { return a.Union(b) }, 1.5, Vec3{0, 0, 0}, Vec3{1.5, 1, 1}},
		{"difference", func() (*Manifold, error) { return a.Difference(b) }, 0.5, Vec3{0, 0, 0}, Vec3{0.5, 1, 1}},
		{"intersection", func() (*Manifold, error) { return a.Intersection(b) }, 0.5, Vec3{0.5, 0, 0}, Vec3{1, 1, 1}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m := own(t)(tc.op())
			if err := m.Status(); err != nil {
				t.Fatal(err)
			}
			if v := volume(t, m); !near(v, tc.vol, 1e-9) {
				t.Errorf("volume = %v, want %v", v, tc.vol)
			}
			assertBox(t, bbox(t, m), tc.min, tc.max)
		})
	}
}

func TestCylinderMinusCube(t *testing.T) {
	// One of the pure-Go comparison fixtures: the cube's z faces are coplanar
	// with the cylinder's caps. Removing the x>0, y>0 quadrant leaves 3/4.
	const segs = 32
	cyl := own(t)(Cylinder(1, 1, 1, segs, false))
	quad := own(t)(Cube(2, 2, 1, false))
	m := own(t)(cyl.Difference(quad))
	want := 0.75 * (segs / 2.0) * math.Sin(2*math.Pi/segs)
	if v := volume(t, m); !near(v, want, 1e-9) {
		t.Errorf("volume = %v, want %v", v, want)
	}
	assertWatertight(t, m)
}

func TestEmptyResult(t *testing.T) {
	a := own(t)(Cube(1, 1, 1, false))
	m := own(t)(a.Difference(a))
	empty, err := m.IsEmpty()
	if err != nil {
		t.Fatal(err)
	}
	if !empty {
		t.Error("A − A is not empty")
	}
	if v := volume(t, m); v != 0 {
		t.Errorf("volume = %v, want 0", v)
	}
	mesh, err := m.MeshGL()
	if err != nil {
		t.Fatal(err)
	}
	if mesh.NumTri() != 0 || mesh.NumVert() != 0 {
		t.Errorf("mesh has %d tris, %d verts, want 0, 0", mesh.NumTri(), mesh.NumVert())
	}
}

// signedVolume computes the volume enclosed by a mesh via the divergence
// theorem. It is positive only if triangles wind counter-clockwise from outside.
func signedVolume(s *MeshGL) float64 {
	pos := func(i uint32) [3]float64 {
		o := int(i) * s.NumProp
		return [3]float64{float64(s.VertProperties[o]), float64(s.VertProperties[o+1]), float64(s.VertProperties[o+2])}
	}
	var sum float64
	for i := 0; i < len(s.TriVerts); i += 3 {
		a, b, c := pos(s.TriVerts[i]), pos(s.TriVerts[i+1]), pos(s.TriVerts[i+2])
		sum += a[0]*(b[1]*c[2]-b[2]*c[1]) - a[1]*(b[0]*c[2]-b[2]*c[0]) + a[2]*(b[0]*c[1]-b[1]*c[0])
	}
	return sum / 6
}

// assertWatertight checks that every directed edge has exactly one opposite
// partner, i.e. the mesh is closed and consistently oriented.
func assertWatertight(t *testing.T, m *Manifold) {
	t.Helper()
	s, err := m.MeshGL()
	if err != nil {
		t.Fatal(err)
	}
	type edge struct{ a, b uint32 }
	count := map[edge]int{}
	for i := 0; i < len(s.TriVerts); i += 3 {
		for k := range 3 {
			count[edge{s.TriVerts[i+k], s.TriVerts[i+(k+1)%3]}]++
		}
	}
	for e, n := range count {
		if n != 1 || count[edge{e.b, e.a}] != 1 {
			t.Fatalf("edge %v used %d times, reverse %d times: not watertight", e, n, count[edge{e.b, e.a}])
		}
	}
}

func TestMesh(t *testing.T) {
	cube := own(t)(Cube(1, 1, 1, false))
	s, err := cube.MeshGL()
	if err != nil {
		t.Fatal(err)
	}
	if s.NumProp != 3 {
		t.Fatalf("NumProp = %d, want 3", s.NumProp)
	}
	if s.NumVert() != 8 || s.NumTri() != 12 {
		t.Fatalf("cube mesh has %d verts, %d tris, want 8, 12", s.NumVert(), s.NumTri())
	}
	for _, i := range s.TriVerts {
		if int(i) >= s.NumVert() {
			t.Fatalf("triangle index %d out of range (%d verts)", i, s.NumVert())
		}
	}
	if v := signedVolume(s); !near(v, 1, 1e-6) {
		t.Errorf("mesh signed volume = %v, want 1 (outward winding)", v)
	}
	assertWatertight(t, cube)

	// A curved Boolean result: mesh volume must match Manifold's volume.
	sph := own(t)(Sphere(1, 48))
	u := own(t)(sph.Union(own(t)(sph.Translate(0.7, 0, 0))))
	us, err := u.MeshGL()
	if err != nil {
		t.Fatal(err)
	}
	if v, want := signedVolume(us), volume(t, u); !near(v, want, 1e-4*want) {
		t.Errorf("mesh signed volume = %v, Manifold volume = %v", v, want)
	}
	assertWatertight(t, u)
}

func TestOperandsCanBeClosedBeforeEvaluation(t *testing.T) {
	a, err := Cube(1, 1, 1, false)
	if err != nil {
		t.Fatal(err)
	}
	b0, err := Cube(1, 1, 1, false)
	if err != nil {
		t.Fatal(err)
	}
	b, err := b0.Translate(0.5, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	u := own(t)(a.Union(b))
	// The union is still unevaluated; its operands go away first.
	a.Close()
	b0.Close()
	b.Close()
	if v := volume(t, u); !near(v, 1.5, 1e-9) {
		t.Errorf("volume = %v, want 1.5", v)
	}
}

func TestClosed(t *testing.T) {
	m, err := Cube(1, 1, 1, false)
	if err != nil {
		t.Fatal(err)
	}
	open := own(t)(Cube(1, 1, 1, false))
	if err := m.Close(); err != nil {
		t.Fatal(err)
	}
	if err := m.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	var nilM *Manifold
	if err := nilM.Close(); err != nil {
		t.Fatalf("nil Close: %v", err)
	}

	calls := map[string]func(*Manifold) error{
		"Status":      func(m *Manifold) error { return m.Status() },
		"Volume":      func(m *Manifold) error { _, err := m.Volume(); return err },
		"IsEmpty":     func(m *Manifold) error { _, err := m.IsEmpty(); return err },
		"BoundingBox": func(m *Manifold) error { _, err := m.BoundingBox(); return err },
		"Mesh":        func(m *Manifold) error { _, err := m.MeshGL(); return err },
		"Translate":   func(m *Manifold) error { _, err := m.Translate(1, 0, 0); return err },
		"Rotate":      func(m *Manifold) error { _, err := m.Rotate(0, 0, 90); return err },
		"Scale":       func(m *Manifold) error { _, err := m.Scale(2, 2, 2); return err },
		"Union":       func(m *Manifold) error { _, err := m.Union(open); return err },
		"Difference":  func(m *Manifold) error { _, err := m.Difference(open); return err },
		"Intersection": func(m *Manifold) error {
			_, err := m.Intersection(open)
			return err
		},
		"open.Union(closed)": func(m *Manifold) error { _, err := open.Union(m); return err },
		"open.Union(nil)":    func(*Manifold) error { _, err := open.Union(nil); return err },
	}
	for name, call := range calls {
		for recv, r := range map[string]*Manifold{"closed": m, "nil": nil} {
			if err := call(r); !errors.Is(err, ErrClosed) {
				t.Errorf("%s on %s: err = %v, want ErrClosed", name, recv, err)
			}
		}
	}
}

func TestCloseFreesExactlyOnce(t *testing.T) {
	base := liveHandles.Load()
	var ms []*Manifold
	for range 50 {
		m, err := Sphere(1, 16)
		if err != nil {
			t.Fatal(err)
		}
		ms = append(ms, m)
	}
	if got := liveHandles.Load(); got != base+50 {
		t.Fatalf("live = %d, want %d", got, base+50)
	}
	for _, m := range ms {
		m.Close()
		m.Close()
	}
	if got := liveHandles.Load(); got != base {
		t.Fatalf("live after Close = %d, want %d", got, base)
	}
	// Closed handles become garbage; their cleanups were stopped, so the
	// GC must not free them a second time (that would drive the count below base).
	ms = nil
	for range 5 {
		runtime.GC()
		time.Sleep(10 * time.Millisecond)
	}
	if got := liveHandles.Load(); got != base {
		t.Fatalf("live after GC = %d, want %d (double free?)", got, base)
	}
}

func TestCleanupFreesUnclosedHandles(t *testing.T) {
	base := liveHandles.Load()
	func() {
		for range 50 {
			if _, err := Sphere(1, 16); err != nil {
				t.Fatal(err)
			}
		}
	}()
	deadline := time.Now().Add(10 * time.Second)
	for liveHandles.Load() != base {
		if time.Now().After(deadline) {
			t.Fatalf("live = %d, want %d: GC cleanup did not free unclosed handles", liveHandles.Load(), base)
		}
		runtime.GC()
		time.Sleep(10 * time.Millisecond)
	}
}

func TestConcurrentEvaluationSharingASubtree(t *testing.T) {
	// Every goroutine subtracts its own cube from one shared sphere handle,
	// as the service will when a cached subtree appears in several requests.
	sphere := own(t)(Sphere(1, 32))
	const n = 8
	results := make([]float64, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, err := Cube(1, 1, 1, false)
			if err != nil {
				errs[i] = err
				return
			}
			defer c.Close()
			moved, err := c.Translate(float64(i)/n-0.5, 0, 0)
			if err != nil {
				errs[i] = err
				return
			}
			defer moved.Close()
			d, err := sphere.Difference(moved)
			if err != nil {
				errs[i] = err
				return
			}
			defer d.Close()
			results[i], errs[i] = d.Volume()
		}()
	}
	wg.Wait()

	for i := range n {
		if errs[i] != nil {
			t.Fatalf("goroutine %d: %v", i, errs[i])
		}
		c := own(t)(Cube(1, 1, 1, false))
		d := own(t)(sphere.Difference(own(t)(c.Translate(float64(i)/n-0.5, 0, 0))))
		if want := volume(t, d); results[i] != want {
			t.Errorf("goroutine %d: volume %v, sequential %v", i, results[i], want)
		}
	}
}

// BenchmarkCgoBaseline is the bare cost of one cgo call: a C function that
// only does arithmetic, with no allocation or locking.
func BenchmarkCgoBaseline(b *testing.B) {
	for b.Loop() {
		CircularSegments(1)
	}
}

// BenchmarkVolumeEvaluated is the cheapest real query: Volume on an
// already-evaluated cube is two cgo calls (status + volume), each of which
// also takes Manifold's internal lock.
func BenchmarkVolumeEvaluated(b *testing.B) {
	m := own(b)(Cube(1, 1, 1, false))
	if _, err := m.Volume(); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := m.Volume(); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkCubeCreateClose(b *testing.B) {
	for b.Loop() {
		m, err := Cube(1, 1, 1, false)
		if err != nil {
			b.Fatal(err)
		}
		m.Close()
	}
}

// BenchmarkMesh measures copying an evaluated sphere's mesh into Go: one cgo
// call per array regardless of size. The triangle count is reported as a metric.
func BenchmarkMesh(b *testing.B) {
	m := own(b)(Sphere(1, 128))
	s, err := m.MeshGL()
	if err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := m.MeshGL(); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportMetric(float64(s.NumTri()), "tris") // after the loop: b.Loop resets metrics
}

func TestConcurrentQueriesOfOneUnevaluatedHandle(t *testing.T) {
	// The first queries race to force the same lazy Boolean; Manifold must
	// evaluate it once, under its own lock, and every goroutine must see the
	// same result.
	for range 20 {
		a := own(t)(Sphere(1, 64))
		b := own(t)(Cube(1, 1, 1, false))
		d := own(t)(a.Difference(b))
		const n = 8
		vols := make([]float64, n)
		tris := make([]int, n)
		errs := make([]error, n)
		var wg sync.WaitGroup
		for i := range n {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if i%2 == 0 {
					vols[i], errs[i] = d.Volume()
				} else {
					var mesh *MeshGL
					if mesh, errs[i] = d.MeshGL(); errs[i] == nil {
						tris[i] = mesh.NumTri()
						vols[i] = signedVolume(mesh)
					}
				}
			}()
		}
		wg.Wait()
		want, wantTri := volume(t, d), must[int](t)(d.NumTri())
		for i := range n {
			if errs[i] != nil {
				t.Fatalf("goroutine %d: %v", i, errs[i])
			}
			if !near(vols[i], want, 1e-5) || (i%2 == 1 && tris[i] != wantTri) {
				t.Fatalf("goroutine %d: volume %v / %d tris, want %v / %d", i, vols[i], tris[i], want, wantTri)
			}
		}
	}
}
