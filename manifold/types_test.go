package manifold

import (
	"math"
	"math/rand/v2"
	"testing"
)

// Box and Rect are Go ports of Manifold's C++ structs. These tests compare
// every operation with manifoldc's own implementation (cref.go) on random
// inputs. Coordinates come from a small integer grid so that boundary cases
// (touching, equal corners, zero size) occur often. Results must match
// exactly: both sides do the same IEEE operations in the same order.

func randBox(r *rand.Rand) Box {
	g := func() float64 { return float64(r.IntN(7) - 3) }
	return NewBox(Vec3{g(), g(), g()}, Vec3{g(), g(), g()})
}

func randRect(r *rand.Rand) Rect {
	g := func() float64 { return float64(r.IntN(7) - 3) }
	return NewRect(Vec2{g(), g()}, Vec2{g(), g()})
}

func TestBoxMatchesManifold(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	g := func() float64 { return float64(r.IntN(7)-3) * 0.5 }
	for i := range 2000 {
		b, o := randBox(r), randBox(r)
		p, v := Vec3{g(), g(), g()}, Vec3{g(), g(), g()}
		var m Mat3x4
		for c := range m {
			m[c] = Vec3{g(), g(), g()}
		}
		want := cBoxReference(b, p, o, m, v)
		got := boxRef{
			Size: b.Size(), Center: b.Center(), Scale: b.Scale(),
			Contains: b.Contains(p), ContainsBox: b.ContainsBox(o), Overlaps: b.Overlaps(o),
			OverlapsPointXY: b.OverlapsPointXY(p), Finite: b.IsFinite(),
			Include: b.IncludePoint(p), Union: b.Union(o), Transform: b.Transform(m),
			Translate: b.Translate(v), Mul: b.Mul(v),
		}
		if got != want {
			t.Fatalf("case %d: b=%v o=%v p=%v m=%v v=%v\n got %+v\nwant %+v", i, b, o, p, m, v, got, want)
		}
	}
}

func TestRectMatchesManifold(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	g := func() float64 { return float64(r.IntN(7)-3) * 0.5 }
	for i := range 2000 {
		a, o := randRect(r), randRect(r)
		p, v := Vec2{g(), g()}, Vec2{g(), g()}
		var m Mat2x3
		for c := range m {
			m[c] = Vec2{g(), g()}
		}
		want := cRectReference(a, p, o, m, v)
		got := rectRef{
			Size: a.Size(), Center: a.Center(), Scale: a.Scale(),
			Contains: a.Contains(p), ContainsRect: a.ContainsRect(o), Overlaps: a.Overlaps(o),
			Empty: a.IsEmpty(), Fin: a.IsFinite(),
			Include: a.IncludePoint(p), Union: a.Union(o), Transform: a.Transform(m),
			Translate: a.Translate(v), Mul: a.Mul(v),
		}
		if got != want {
			t.Fatalf("case %d: a=%v o=%v p=%v m=%v v=%v\n got %+v\nwant %+v", i, a, o, p, m, v, got, want)
		}
	}
}

func TestEmptyBoxAndRect(t *testing.T) {
	e := EmptyBox()
	if e.IsFinite() || e.Contains(Vec3{}) {
		t.Fatalf("EmptyBox = %v should be non-finite and contain nothing", e)
	}
	grown := e.IncludePoint(Vec3{1, 2, 3}).IncludePoint(Vec3{-1, 0, 5})
	if grown != (Box{Vec3{-1, 0, 3}, Vec3{1, 2, 5}}) {
		t.Fatalf("grown = %v", grown)
	}
	if u := e.Union(grown); u != grown {
		t.Fatalf("EmptyBox ∪ b = %v, want %v", u, grown)
	}

	er := EmptyRect()
	if er.IsFinite() || !er.IsEmpty() {
		t.Fatalf("EmptyRect = %v", er)
	}
	r := er.IncludePoint(Vec2{1, 1}).IncludePoint(Vec2{3, 2})
	if r != (Rect{Vec2{1, 1}, Vec2{3, 2}}) || r.Area() != 2 {
		t.Fatalf("rect = %v area %v", r, r.Area())
	}
	if !math.IsInf(EmptyBox().Size().X, -1) {
		t.Fatal("EmptyBox size should be -Inf")
	}
}

func TestMatApply(t *testing.T) {
	if p := Identity3x4.Apply(Vec3{1, 2, 3}); p != (Vec3{1, 2, 3}) {
		t.Fatalf("identity: %v", p)
	}
	if p := Identity2x3.Apply(Vec2{1, 2}); p != (Vec2{1, 2}) {
		t.Fatalf("identity: %v", p)
	}
	// 90° about Z plus a shift.
	m := Mat3x4{{0, 1, 0}, {-1, 0, 0}, {0, 0, 1}, {10, 0, 0}}
	if p := m.Apply(Vec3{1, 0, 0}); p != (Vec3{10, 1, 0}) {
		t.Fatalf("rotate: %v", p)
	}
}
