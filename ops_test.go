package manifold

import (
	"errors"
	"math"
	"testing"
)

func cube(t testing.TB) *Manifold { return own(t)(Cube(1, 1, 1, false)) }

func must[T any](t testing.TB) func(T, error) T {
	return func(v T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

// regularPrismVolume is the exact volume of Manifold's n-sided cylinder.
func regularPrismVolume(n int, r, h float64) float64 {
	return h * float64(n) / 2 * r * r * math.Sin(2*math.Pi/float64(n))
}

func TestEmptyAndTetrahedron(t *testing.T) {
	e := own(t)(Empty(), nil)
	if empty := must[bool](t)(e.IsEmpty()); !empty {
		t.Error("Empty() is not empty")
	}
	tet := own(t)(Tetrahedron(), nil)
	// Vertices (±1, ±1, ±1) with an even number of minus signs: volume 8/3.
	if v := volume(t, tet); !near(v, 8.0/3, 1e-12) {
		t.Errorf("tetrahedron volume = %v, want 8/3", v)
	}
	if n := must[int](t)(tet.NumTri()); n != 4 {
		t.Errorf("tetrahedron has %d triangles", n)
	}
}

func TestCubeInfo(t *testing.T) {
	c := cube(t)
	checks := []struct {
		name      string
		got, want float64
	}{
		{"SurfaceArea", must[float64](t)(c.SurfaceArea()), 6},
		{"Genus", float64(must[int](t)(c.Genus())), 0},
		{"NumVert", float64(must[int](t)(c.NumVert())), 8},
		{"NumEdge", float64(must[int](t)(c.NumEdge())), 18},
		{"NumTri", float64(must[int](t)(c.NumTri())), 12},
		{"NumProp", float64(must[int](t)(c.NumProp())), 0},
		{"NumPropVert", float64(must[int](t)(c.NumPropVert())), 8},
	}
	for _, ch := range checks {
		if ch.got != ch.want {
			t.Errorf("%s = %v, want %v", ch.name, ch.got, ch.want)
		}
	}
	if eps := must[float64](t)(c.Epsilon()); !(eps > 0 && eps < 1e-6) {
		t.Errorf("Epsilon = %v", eps)
	}
	if tol := must[float64](t)(c.Tolerance()); tol < 0 {
		t.Errorf("Tolerance = %v", tol)
	}
}

func TestCloneAndAsOriginal(t *testing.T) {
	c, err := Cube(1, 1, 1, false)
	if err != nil {
		t.Fatal(err)
	}
	clone := own(t)(c.Clone())
	c.Close()
	if v := volume(t, clone); v != 1 {
		t.Errorf("clone volume after closing original = %v", v)
	}

	u := own(t)(clone.Union(own(t)(clone.Translate(0.5, 0, 0))))
	if id := must[int](t)(u.OriginalID()); id != -1 {
		t.Errorf("Boolean result OriginalID = %d, want -1", id)
	}
	orig := own(t)(u.AsOriginal())
	if id := must[int](t)(orig.OriginalID()); id < 0 {
		t.Errorf("AsOriginal OriginalID = %d, want >= 0", id)
	}
	if first, next := ReserveIDs(3), ReserveIDs(1); next != first+3 {
		t.Errorf("ReserveIDs: %d then %d, want consecutive blocks", first, next)
	}
}

func TestTransformMirror(t *testing.T) {
	c := cube(t)
	// Same as Rotate(0, 0, 90) then Translate(10, 0, 0).
	m := own(t)(c.Transform(Mat3x4{{0, 1, 0}, {-1, 0, 0}, {0, 0, 1}, {10, 0, 0}}))
	assertBox(t, bbox(t, m), Vec3{9, 0, 0}, Vec3{10, 1, 1})
	id := own(t)(c.Transform(Identity3x4))
	assertBox(t, bbox(t, id), Vec3{0, 0, 0}, Vec3{1, 1, 1})

	mir := own(t)(c.Mirror(Vec3{1, 0, 0}))
	assertBox(t, bbox(t, mir), Vec3{-1, 0, 0}, Vec3{0, 1, 1})
	if v := volume(t, mir); !near(v, 1, 1e-12) {
		t.Errorf("mirrored volume = %v (mirror must keep orientation outward)", v)
	}
}

func TestBooleanOp(t *testing.T) {
	a := cube(t)
	b := own(t)(cube(t).Translate(0.5, 0, 0))
	for op, want := range map[OpType]float64{Add: 1.5, Subtract: 0.5, Intersect: 0.5} {
		if v := volume(t, own(t)(a.Boolean(b, op))); !near(v, want, 1e-12) {
			t.Errorf("Boolean op %d volume = %v, want %v", op, v, want)
		}
	}
	if _, err := a.Boolean(b, OpType(7)); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("bad OpType: err = %v", err)
	}
}

func row(t *testing.T, n int) []*Manifold {
	t.Helper()
	ms := make([]*Manifold, n)
	for i := range ms {
		ms[i] = own(t)(cube(t).Translate(float64(2*i), 0, 0))
	}
	return ms
}

func TestBatchComposeDecompose(t *testing.T) {
	ms := row(t, 3)
	if v := volume(t, own(t)(BatchBoolean(ms, Add))); !near(v, 3, 1e-12) {
		t.Errorf("BatchBoolean Add volume = %v", v)
	}
	big := own(t)(Cube(10, 1, 1, false))
	if v := volume(t, own(t)(BatchBoolean(append([]*Manifold{big}, ms...), Subtract))); !near(v, 7, 1e-12) {
		t.Errorf("BatchBoolean Subtract volume = %v, want 7", v)
	}
	if _, err := BatchBoolean(ms, OpType(-1)); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("bad OpType: %v", err)
	}

	comp := own(t)(Compose(ms))
	if v := volume(t, comp); !near(v, 3, 1e-12) {
		t.Errorf("Compose volume = %v", v)
	}
	parts, err := comp.Decompose()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range parts {
		own(t)(p, nil)
		if v := volume(t, p); !near(v, 1, 1e-12) {
			t.Errorf("part volume = %v", v)
		}
	}
	if len(parts) != 3 {
		t.Fatalf("Decompose gave %d parts, want 3", len(parts))
	}

	closed := own(t)(Cube(1, 1, 1, false))
	closed.Close()
	if _, err := Compose([]*Manifold{ms[0], closed}); !errors.Is(err, ErrClosed) {
		t.Errorf("Compose with closed element: %v", err)
	}
}

func TestSplitAndTrim(t *testing.T) {
	c := cube(t)
	cutter := own(t)(Cube(0.5, 1, 1, false))
	in, out, err := c.Split(cutter)
	if err != nil {
		t.Fatal(err)
	}
	own(t)(in, nil)
	own(t)(out, nil)
	assertBox(t, bbox(t, in), Vec3{0, 0, 0}, Vec3{0.5, 1, 1})
	assertBox(t, bbox(t, out), Vec3{0.5, 0, 0}, Vec3{1, 1, 1})

	above, below, err := c.SplitByPlane(Vec3{1, 0, 0}, 0.5)
	if err != nil {
		t.Fatal(err)
	}
	own(t)(above, nil)
	own(t)(below, nil)
	assertBox(t, bbox(t, above), Vec3{0.5, 0, 0}, Vec3{1, 1, 1})
	assertBox(t, bbox(t, below), Vec3{0, 0, 0}, Vec3{0.5, 1, 1})

	trim := own(t)(c.TrimByPlane(Vec3{0, 0, 1}, 0.25))
	assertBox(t, bbox(t, trim), Vec3{0, 0, 0.25}, Vec3{1, 1, 1})
}

func TestMinkowski(t *testing.T) {
	small := own(t)(Cube(1, 1, 1, true))
	big := own(t)(Cube(2, 2, 2, true))
	if v := volume(t, own(t)(small.MinkowskiSum(small))); !near(v, 8, 1e-9) {
		t.Errorf("cube ⊕ cube volume = %v, want 8", v)
	}
	d := own(t)(big.MinkowskiDifference(small))
	assertBox(t, bbox(t, d), Vec3{-0.5, -0.5, -0.5}, Vec3{0.5, 0.5, 0.5})
}

func TestHulls(t *testing.T) {
	ms := row(t, 2) // [0,1] and [2,3] along x
	u := own(t)(Compose(ms))
	if v := volume(t, own(t)(u.Hull())); !near(v, 3, 1e-9) {
		t.Errorf("Hull volume = %v, want 3", v)
	}
	if v := volume(t, own(t)(BatchHull(ms))); !near(v, 3, 1e-9) {
		t.Errorf("BatchHull volume = %v, want 3", v)
	}
	tet := own(t)(HullPoints([]Vec3{{1, 1, 1}, {1, -1, -1}, {-1, 1, -1}, {-1, -1, 1}, {0, 0, 0}}), nil)
	if v := volume(t, tet); !near(v, 8.0/3, 1e-9) {
		t.Errorf("HullPoints volume = %v, want 8/3", v)
	}
	// Degenerate input is not an error in Manifold; it gives zero volume.
	flat := own(t)(HullPoints([]Vec3{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}}), nil)
	if v := volume(t, flat); v != 0 {
		t.Errorf("hull of 3 points volume = %v, want 0", v)
	}
}

// shoelace returns the signed area of a polygon set (holes negative).
func shoelace(ps Polygons) float64 {
	var a float64
	for _, p := range ps {
		for i := range p {
			j := (i + 1) % len(p)
			a += p[i].X*p[j].Y - p[j].X*p[i].Y
		}
	}
	return a / 2
}

func TestSliceProjectExtrudeRevolve(t *testing.T) {
	c := cube(t)
	sl := must[Polygons](t)(c.Slice(0.5))
	if len(sl) != 1 || !near(shoelace(sl), 1, 1e-12) {
		t.Errorf("Slice = %v (area %v), want one unit square", sl, shoelace(sl))
	}
	if pr := must[Polygons](t)(c.Project()); !near(shoelace(pr), 1, 1e-12) {
		t.Errorf("Project area = %v", shoelace(pr))
	}
	if empty := must[Polygons](t)(c.Slice(5)); len(empty) != 0 {
		t.Errorf("Slice above the cube = %v", empty)
	}

	square := Polygons{{{0, 0}, {1, 0}, {1, 1}, {0, 1}}}
	if v := volume(t, own(t)(Extrude(square, 2, 0, 0, Vec2{1, 1}))); !near(v, 2, 1e-12) {
		t.Errorf("Extrude volume = %v", v)
	}
	pyr := own(t)(Extrude(square, 3, 0, 0, Vec2{0, 0}))
	if v := volume(t, pyr); !near(v, 1, 1e-12) {
		t.Errorf("pyramid volume = %v, want 1", v)
	}
	twisted := own(t)(Extrude(square, 1, 8, 45, Vec2{1, 1}))
	if err := twisted.Status(); err != nil {
		t.Errorf("twisted extrude: %v", err)
	}

	// A 1×1 square at radius 1..2, revolved: a polygonal torus.
	ring := Polygons{{{1, 0}, {2, 0}, {2, 1}, {1, 1}}}
	const segs = 64
	tor := own(t)(Revolve(ring, segs, 360))
	want := regularPrismVolume(segs, 2, 1) - regularPrismVolume(segs, 1, 1)
	if v := volume(t, tor); !near(v, want, 1e-9) {
		t.Errorf("Revolve volume = %v, want %v", v, want)
	}
	if g := must[int](t)(tor.Genus()); g != 1 {
		t.Errorf("torus genus = %d, want 1", g)
	}
	// Explicit segments divide the given angle: 32 segments over 180° matches
	// half of the 64-segment full turn exactly.
	half := own(t)(Revolve(ring, segs/2, 180))
	if v := volume(t, half); !near(v, want/2, 1e-9) {
		t.Errorf("half revolve volume = %v, want %v", v, want/2)
	}
	if _, err := Revolve(Polygons{{{-2, 0}, {-1, 0}, {-1, 1}}}, 16, 360); !errors.Is(err, InvalidConstruction) {
		t.Errorf("revolving only negative X: err = %v, want InvalidConstruction", err)
	}
}

func TestRefineSmoothSimplify(t *testing.T) {
	c := cube(t)
	fine := own(t)(c.RefineToLength(0.25))
	if n := must[int](t)(fine.NumTri()); n <= 12 {
		t.Errorf("RefineToLength gave %d triangles", n)
	}
	if v := volume(t, fine); !near(v, 1, 1e-9) {
		t.Errorf("refined flat cube volume = %v", v)
	}
	simple := own(t)(fine.Simplify(0))
	if n := must[int](t)(simple.NumTri()); n != 12 {
		t.Errorf("Simplify gave %d triangles, want 12", n)
	}
	tol := own(t)(c.SetTolerance(0.01))
	if got := must[float64](t)(tol.Tolerance()); !near(got, 0.01, 1e-12) {
		t.Errorf("Tolerance after SetTolerance = %v", got)
	}

	tet := own(t)(Tetrahedron(), nil)
	r := own(t)(tet.Refine(3))
	if n := must[int](t)(r.NumTri()); n != 4*9 {
		t.Errorf("Refine(3) gave %d triangles, want 36", n)
	}
	// A coarse sphere smoothed and refined bulges out towards the true sphere.
	// (Not a tetrahedron: with every edge creased, Manifold v3.5.5 itself
	// refines it to zero volume; reproduced in plain C, see README.)
	coarse := own(t)(Sphere(1, 16))
	smooth := own(t)(coarse.SmoothOut(60, 0))
	rs := own(t)(smooth.Refine(3))
	if v, before := volume(t, rs), volume(t, coarse); !(v > before) {
		t.Errorf("smoothed volume = %v, want > %v", v, before)
	}
	rt := own(t)(smooth.RefineToTolerance(0.01))
	if n, before := must[int](t)(rt.NumTri()), must[int](t)(coarse.NumTri()); n <= before {
		t.Errorf("RefineToTolerance: %d triangles, want more than %d", n, before)
	}

	withNormals := own(t)(tet.CalculateNormals(0, 30))
	if np := must[int](t)(withNormals.NumProp()); np != 3 {
		t.Errorf("CalculateNormals NumProp = %d, want 3", np)
	}
	byNormals := own(t)(own(t)(withNormals.SmoothByNormals(0)).Refine(2))
	if err := byNormals.Status(); err != nil {
		t.Error(err)
	}

	curv := own(t)(own(t)(Sphere(1, 32)).CalculateCurvature(0, 1))
	if np := must[int](t)(curv.NumProp()); np != 2 {
		t.Errorf("CalculateCurvature NumProp = %d, want 2", np)
	}
}

func TestMinGapAndRayCast(t *testing.T) {
	a := cube(t)
	b := own(t)(cube(t).Translate(1.5, 0, 0))
	if g := must[float64](t)(a.MinGap(b, 1)); !near(g, 0.5, 1e-9) {
		t.Errorf("MinGap = %v, want 0.5", g)
	}
	if g := must[float64](t)(a.MinGap(b, 0.1)); !near(g, 0.1, 1e-12) {
		t.Errorf("MinGap beyond search length = %v, want 0.1", g)
	}

	hits := must[[]RayHit](t)(a.RayCast(Vec3{0.3, 0.4, -1}, Vec3{0.3, 0.4, 2}))
	if len(hits) != 2 {
		t.Fatalf("RayCast hits = %+v, want 2", hits)
	}
	if hits[0].Distance > hits[1].Distance {
		hits[0], hits[1] = hits[1], hits[0]
	}
	want := []RayHit{
		{Distance: 1.0 / 3, Position: Vec3{0.3, 0.4, 0}, Normal: Vec3{0, 0, -1}},
		{Distance: 2.0 / 3, Position: Vec3{0.3, 0.4, 1}, Normal: Vec3{0, 0, 1}},
	}
	for i, w := range want {
		h := hits[i]
		if !near(h.Distance, w.Distance, 1e-9) || !nearVec3(h.Position, w.Position, 1e-9) || !nearVec3(h.Normal, w.Normal, 1e-9) {
			t.Errorf("hit %d = %+v, want %+v", i, h, w)
		}
		if h.FaceID >= 12 {
			t.Errorf("hit %d FaceID = %d, want < 12", i, h.FaceID)
		}
	}
	if miss := must[[]RayHit](t)(a.RayCast(Vec3{5, 5, -1}, Vec3{5, 5, 2})); len(miss) != 0 {
		t.Errorf("miss = %+v", miss)
	}
}

func TestQuality(t *testing.T) {
	t.Cleanup(ResetToCircularDefaults)
	SetCircularSegments(8)
	if n := CircularSegments(100); n != 8 {
		t.Errorf("CircularSegments with fixed count = %d", n)
	}
	cyl := own(t)(Cylinder(1, 1, 1, 0, false))
	if v := volume(t, cyl); !near(v, regularPrismVolume(8, 1, 1), 1e-12) {
		t.Errorf("default-segment cylinder volume = %v, want octagonal prism", v)
	}
	ResetToCircularDefaults()
	small, large := CircularSegments(0.1), CircularSegments(100)
	if small >= large {
		t.Errorf("default segments: r=0.1 → %d, r=100 → %d; want more for larger radius", small, large)
	}
	SetMinCircularAngle(90)
	if n := CircularSegments(100); n != 4 {
		t.Errorf("min angle 90° gives %d segments, want 4", n)
	}
	ResetToCircularDefaults()
	SetMinCircularEdgeLength(100)
	if n := CircularSegments(1); n > 4 {
		t.Errorf("huge min edge length gives %d segments", n)
	}
}

func TestNewMethodsReturnErrClosed(t *testing.T) {
	m := own(t)(Cube(1, 1, 1, false))
	m.Close()
	open := cube(t)
	ec := NewExecutionContext()
	defer ec.Close()
	calls := map[string]func() error{
		"Clone":       func() error { _, err := m.Clone(); return err },
		"Transform":   func() error { _, err := m.Transform(Identity3x4); return err },
		"Split":       func() error { _, _, err := m.Split(open); return err },
		"Split(nil)":  func() error { _, _, err := open.Split(nil); return err },
		"Hull":        func() error { _, err := m.Hull(); return err },
		"Warp":        func() error { _, err := m.Warp(func(v Vec3) Vec3 { return v }); return err },
		"SetProps":    func() error { _, err := m.SetProperties(1, func([]float64, Vec3, []float64) {}); return err },
		"MinGap":      func() error { _, err := open.MinGap(m, 1); return err },
		"RayCast":     func() error { _, err := m.RayCast(Vec3{}, Vec3{1, 1, 1}); return err },
		"Decompose":   func() error { _, err := m.Decompose(); return err },
		"MeshGL64":    func() error { _, err := m.MeshGL64(); return err },
		"WithContext": func() error { _, err := m.WithContext(ec); return err },
		"BatchHull":   func() error { _, err := BatchHull([]*Manifold{open, m}); return err },
		"Slice":       func() error { _, err := m.Slice(0); return err },
	}
	for name, call := range calls {
		if err := call(); !errors.Is(err, ErrClosed) {
			t.Errorf("%s: err = %v, want ErrClosed", name, err)
		}
	}
}
