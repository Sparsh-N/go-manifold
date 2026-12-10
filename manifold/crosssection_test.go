package manifold

import (
	"errors"
	"math"
	"runtime"
	"testing"
	"time"
)

func runtimeGC() {
	runtime.GC()
	time.Sleep(10 * time.Millisecond)
}

func ownCS(t testing.TB) func(*CrossSection, error) *CrossSection {
	return func(cs *CrossSection, err error) *CrossSection {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { cs.Close() })
		return cs
	}
}

func area(t *testing.T, cs *CrossSection) float64 {
	t.Helper()
	return must[float64](t)(cs.Area())
}

func bounds(t *testing.T, cs *CrossSection) Rect {
	t.Helper()
	return must[Rect](t)(cs.Bounds())
}

func nearRect(a, b Rect) bool {
	return near(a.Min.X, b.Min.X, 1e-9) && near(a.Min.Y, b.Min.Y, 1e-9) &&
		near(a.Max.X, b.Max.X, 1e-9) && near(a.Max.Y, b.Max.Y, 1e-9)
}

func TestCrossSectionConstructors(t *testing.T) {
	sq := ownCS(t)(Square(2, 3, false), nil)
	if a := area(t, sq); a != 6 {
		t.Errorf("Square area = %v", a)
	}
	if b := bounds(t, sq); b != (Rect{Vec2{0, 0}, Vec2{2, 3}}) {
		t.Errorf("Square bounds = %v", b)
	}
	if b := bounds(t, ownCS(t)(Square(2, 2, true), nil)); b != (Rect{Vec2{-1, -1}, Vec2{1, 1}}) {
		t.Errorf("centred Square bounds = %v", b)
	}
	const segs = 32
	ci := ownCS(t)(Circle(1, segs), nil)
	if a, want := area(t, ci), segs/2.0*math.Sin(2*math.Pi/segs); !near(a, want, 1e-9) {
		t.Errorf("Circle area = %v, want %v", a, want)
	}
	if n := must[int](t)(ci.NumVert()); n != segs {
		t.Errorf("Circle NumVert = %d", n)
	}
	if e := must[bool](t)(ownCS(t)(EmptyCrossSection(), nil).IsEmpty()); !e {
		t.Error("EmptyCrossSection not empty")
	}

	// A square with a square hole: even-odd fill removes the inner region
	// regardless of winding.
	outer := SimplePolygon{{0, 0}, {4, 0}, {4, 4}, {0, 4}}
	inner := SimplePolygon{{1, 1}, {3, 1}, {3, 3}, {1, 3}}
	holed := ownCS(t)(CrossSectionOfPolygons(Polygons{outer, inner}, FillEvenOdd))
	if a := area(t, holed); a != 12 {
		t.Errorf("even-odd area = %v, want 12", a)
	}
	if n := must[int](t)(holed.NumContour()); n != 2 {
		t.Errorf("NumContour = %d, want 2", n)
	}
	// Non-zero fill with both contours counter-clockwise fills the hole.
	if a := area(t, ownCS(t)(CrossSectionOfPolygons(Polygons{outer, inner}, FillNonZero))); a != 16 {
		t.Errorf("non-zero area = %v, want 16", a)
	}
	single := ownCS(t)(CrossSectionOfSimplePolygon(outer, FillPositive))
	if a := area(t, single); a != 16 {
		t.Errorf("simple polygon area = %v", a)
	}
	// Clockwise outline under FillPositive has no positive winding: empty.
	cw := SimplePolygon{{0, 0}, {0, 4}, {4, 4}, {4, 0}}
	if a := area(t, ownCS(t)(CrossSectionOfSimplePolygon(cw, FillPositive))); a != 0 {
		t.Errorf("clockwise FillPositive area = %v, want 0", a)
	}
	if a := area(t, ownCS(t)(CrossSectionOfSimplePolygon(cw, FillNegative))); a != 16 {
		t.Errorf("clockwise FillNegative area = %v, want 16", a)
	}
	if _, err := CrossSectionOfPolygons(nil, FillRule(9)); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("bad FillRule: %v", err)
	}
	if _, err := CrossSectionOfSimplePolygon(nil, FillRule(9)); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("bad FillRule (simple): %v", err)
	}

	polys := must[Polygons](t)(holed.ToPolygons())
	if len(polys) != 2 || !near(math.Abs(shoelace(polys)), 12, 1e-12) {
		t.Errorf("ToPolygons = %v", polys)
	}
	clone := ownCS(t)(holed.Clone())
	if a := area(t, clone); a != 12 {
		t.Errorf("Clone area = %v", a)
	}
}

func TestCrossSectionBooleansAndHulls(t *testing.T) {
	a := ownCS(t)(Square(2, 2, false), nil)
	b := ownCS(t)(ownCS(t)(Square(2, 2, false), nil).Translate(1, 0))
	cases := map[string]struct {
		got  *CrossSection
		want float64
	}{
		"union":        {ownCS(t)(a.Union(b)), 6},
		"difference":   {ownCS(t)(a.Difference(b)), 2},
		"intersection": {ownCS(t)(a.Intersection(b)), 2},
		"Boolean Add":  {ownCS(t)(a.Boolean(b, Add)), 6},
		"batch":        {ownCS(t)(BatchBooleanCrossSections([]*CrossSection{a, b}, Intersect)), 2},
	}
	for name, c := range cases {
		if got := area(t, c.got); got != c.want {
			t.Errorf("%s area = %v, want %v", name, got, c.want)
		}
	}
	if _, err := a.Boolean(b, OpType(5)); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("bad op: %v", err)
	}
	if _, err := BatchBooleanCrossSections([]*CrossSection{a}, OpType(5)); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("bad op (batch): %v", err)
	}

	// Two unit squares 2 apart: hull is a 3×1 rectangle.
	s1 := ownCS(t)(Square(1, 1, false), nil)
	s2 := ownCS(t)(s1.Translate(2, 0))
	pair := ownCS(t)(ComposeCrossSections([]*CrossSection{s1, s2}))
	if a := area(t, pair); a != 2 {
		t.Errorf("Compose area = %v", a)
	}
	parts := must[[]*CrossSection](t)(pair.Decompose())
	for _, p := range parts {
		ownCS(t)(p, nil)
	}
	if len(parts) != 2 {
		t.Errorf("Decompose gave %d parts", len(parts))
	}
	for name, h := range map[string]*CrossSection{
		"Hull":      ownCS(t)(pair.Hull()),
		"BatchHull": ownCS(t)(BatchHullCrossSections([]*CrossSection{s1, s2})),
		"HullPolys": ownCS(t)(HullPolygons(Polygons{{{0, 0}, {1, 0}, {1, 1}, {0, 1}}, {{2, 0}, {3, 0}, {3, 1}, {2, 1}}}), nil),
	} {
		if a := area(t, h); !near(a, 3, 1e-12) {
			t.Errorf("%s area = %v, want 3", name, a)
		}
	}
	// Hull of a non-convex L shape fills in the notch.
	l := SimplePolygon{{0, 0}, {2, 0}, {2, 1}, {1, 1}, {1, 2}, {0, 2}}
	if a := area(t, ownCS(t)(HullSimplePolygon(l), nil)); !near(a, 3.5, 1e-12) {
		t.Errorf("HullSimplePolygon area = %v, want 3.5", a)
	}
}

func TestCrossSectionTransforms(t *testing.T) {
	sq := ownCS(t)(Square(2, 1, false), nil)
	tests := []struct {
		name string
		got  *CrossSection
		want Rect
	}{
		{"Translate", ownCS(t)(sq.Translate(1, 2)), Rect{Vec2{1, 2}, Vec2{3, 3}}},
		{"Rotate 90", ownCS(t)(sq.Rotate(90)), Rect{Vec2{-1, 0}, Vec2{0, 2}}},
		{"Scale", ownCS(t)(sq.Scale(3, 2)), Rect{Vec2{0, 0}, Vec2{6, 2}}},
		{"Mirror", ownCS(t)(sq.Mirror(Vec2{1, 0})), Rect{Vec2{-2, 0}, Vec2{0, 1}}},
		{"Transform", ownCS(t)(sq.Transform(Mat2x3{{0, 1}, {-1, 0}, {5, 5}})), Rect{Vec2{4, 5}, Vec2{5, 7}}},
		{"Warp", ownCS(t)(sq.Warp(func(v Vec2) Vec2 { return Vec2{v.X, v.Y + v.X} })), Rect{Vec2{0, 0}, Vec2{2, 3}}},
	}
	for _, tc := range tests {
		if got := bounds(t, tc.got); !nearRect(got, tc.want) {
			t.Errorf("%s bounds = %v, want %v", tc.name, got, tc.want)
		}
		if a := area(t, tc.got); !(a > 0) {
			t.Errorf("%s area = %v (orientation flipped?)", tc.name, a)
		}
	}
	if _, err := sq.Warp(nil); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("nil warp: %v", err)
	}

	// Offsets of a unit square by 0.5.
	unit := ownCS(t)(Square(1, 1, false), nil)
	if a := area(t, ownCS(t)(unit.Offset(0.5, JoinMiter, 2, 0))); !near(a, 4, 1e-9) {
		t.Errorf("miter offset area = %v, want 4", a)
	}
	round := area(t, ownCS(t)(unit.Offset(0.5, JoinRound, 2, 64)))
	if want := 1 + 4*0.5 + math.Pi*0.25; !near(round, want, 0.01) {
		t.Errorf("round offset area = %v, want ≈ %v", round, want)
	}
	if a := area(t, ownCS(t)(unit.Offset(-0.25, JoinSquare, 2, 0))); !near(a, 0.25, 1e-9) {
		t.Errorf("inset area = %v, want 0.25", a)
	}
	bevel := area(t, ownCS(t)(unit.Offset(0.5, JoinBevel, 2, 0)))
	if !(bevel > 3 && bevel < 4) {
		t.Errorf("bevel offset area = %v, want between square-cut 3.5ish and miter 4", bevel)
	}
	if _, err := unit.Offset(1, JoinType(9), 2, 0); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("bad JoinType: %v", err)
	}

	// Simplify drops a nearly collinear point.
	bumpy := ownCS(t)(CrossSectionOfSimplePolygon(SimplePolygon{{0, 0}, {1, 1e-6}, {2, 0}, {2, 2}, {0, 2}}, FillPositive))
	if n := must[int](t)(ownCS(t)(bumpy.Simplify(1e-3)).NumVert()); n != 4 {
		t.Errorf("Simplify left %d vertices, want 4", n)
	}
}

func TestCrossSectionTo3D(t *testing.T) {
	sq := ownCS(t)(Square(1, 1, false), nil)
	if v := volume(t, own(t)(sq.Extrude(2, 0, 0, Vec2{1, 1}))); !near(v, 2, 1e-12) {
		t.Errorf("Extrude volume = %v", v)
	}
	ring := ownCS(t)(sq.Translate(1, 0))
	const segs = 48
	want := regularPrismVolume(segs, 2, 1) - regularPrismVolume(segs, 1, 1)
	if v := volume(t, own(t)(ring.Revolve(segs, 360))); !near(v, want, 1e-9) {
		t.Errorf("Revolve volume = %v, want %v", v, want)
	}
}

func TestCrossSectionClosed(t *testing.T) {
	cs := Square(1, 1, false)
	cs.Close()
	open := ownCS(t)(Square(1, 1, false), nil)
	calls := map[string]func() error{
		"Area":       func() error { _, err := cs.Area(); return err },
		"Bounds":     func() error { _, err := cs.Bounds(); return err },
		"ToPolygons": func() error { _, err := cs.ToPolygons(); return err },
		"Union":      func() error { _, err := open.Union(cs); return err },
		"Translate":  func() error { _, err := cs.Translate(1, 1); return err },
		"Warp":       func() error { _, err := cs.Warp(func(v Vec2) Vec2 { return v }); return err },
		"Decompose":  func() error { _, err := cs.Decompose(); return err },
		"Compose":    func() error { _, err := ComposeCrossSections([]*CrossSection{open, cs}); return err },
		"Extrude":    func() error { _, err := cs.Extrude(1, 0, 0, Vec2{1, 1}); return err },
	}
	for name, call := range calls {
		if err := call(); !errors.Is(err, ErrClosed) {
			t.Errorf("%s: err = %v, want ErrClosed", name, err)
		}
	}
}
