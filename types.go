package manifold

/*
#include <manifold/manifoldc.h>
*/
import "C"

import "math"

// Vec2 is a 2D point or vector.
type Vec2 struct{ X, Y float64 }

// Vec3 is a 3D point or vector.
type Vec3 struct{ X, Y, Z float64 }

// Mat3x4 is an affine 3D transform stored as four columns: the images of the
// X, Y and Z unit vectors, then the translation. A point p maps to
// p.X*M[0] + p.Y*M[1] + p.Z*M[2] + M[3].
type Mat3x4 [4]Vec3

// Mat2x3 is an affine 2D transform stored as three columns: the images of the
// X and Y unit vectors, then the translation.
type Mat2x3 [3]Vec2

// Identity3x4 is the identity 3D transform.
var Identity3x4 = Mat3x4{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}, {0, 0, 0}}

// Identity2x3 is the identity 2D transform.
var Identity2x3 = Mat2x3{{1, 0}, {0, 1}, {0, 0}}

// Apply transforms the point p.
func (m Mat3x4) Apply(p Vec3) Vec3 {
	return Vec3{
		p.X*m[0].X + p.Y*m[1].X + p.Z*m[2].X + m[3].X,
		p.X*m[0].Y + p.Y*m[1].Y + p.Z*m[2].Y + m[3].Y,
		p.X*m[0].Z + p.Y*m[1].Z + p.Z*m[2].Z + m[3].Z,
	}
}

// Apply transforms the point p.
func (m Mat2x3) Apply(p Vec2) Vec2 {
	return Vec2{
		p.X*m[0].X + p.Y*m[1].X + m[2].X,
		p.X*m[0].Y + p.Y*m[1].Y + m[2].Y,
	}
}

// OpType selects a Boolean operation.
type OpType int

const (
	Add       OpType = C.MANIFOLD_ADD       // union
	Subtract  OpType = C.MANIFOLD_SUBTRACT  // difference
	Intersect OpType = C.MANIFOLD_INTERSECT // intersection
)

// FillRule decides which regions of self-overlapping or nested polygons are
// filled when building a CrossSection.
type FillRule int

const (
	FillEvenOdd  FillRule = C.MANIFOLD_FILL_RULE_EVEN_ODD
	FillNonZero  FillRule = C.MANIFOLD_FILL_RULE_NON_ZERO
	FillPositive FillRule = C.MANIFOLD_FILL_RULE_POSITIVE
	FillNegative FillRule = C.MANIFOLD_FILL_RULE_NEGATIVE
)

// JoinType selects how corners are treated by CrossSection.Offset.
type JoinType int

const (
	JoinSquare JoinType = C.MANIFOLD_JOIN_TYPE_SQUARE
	JoinRound  JoinType = C.MANIFOLD_JOIN_TYPE_ROUND
	JoinMiter  JoinType = C.MANIFOLD_JOIN_TYPE_MITER
	JoinBevel  JoinType = C.MANIFOLD_JOIN_TYPE_BEVEL
)

func (o OpType) valid() bool   { return o >= Add && o <= Intersect }
func (f FillRule) valid() bool { return f >= FillEvenOdd && f <= FillNegative }
func (j JoinType) valid() bool { return j >= JoinSquare && j <= JoinBevel }

// The helpers below match linalg's component-wise min/max exactly
// (a < b ? a : b and a < b ? b : a), including their behaviour with NaN.
func lmin(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

func lmax(a, b float64) float64 {
	if a < b {
		return b
	}
	return a
}

func finite(v float64) bool { return !math.IsInf(v, 0) && !math.IsNaN(v) }

// Box is an axis-aligned 3D box. It is a plain value, a Go port of Manifold's
// Box (covering the manifold_box_* C functions) so it needs no cgo calls. The
// zero value is NOT empty; use EmptyBox for a box that contains nothing.
type Box struct{ Min, Max Vec3 }

// EmptyBox returns the empty box (min +Inf, max -Inf), which Union grows from.
func EmptyBox() Box {
	inf := math.Inf(1)
	return Box{Vec3{inf, inf, inf}, Vec3{-inf, -inf, -inf}}
}

// NewBox returns the box spanned by two corners, in any order.
func NewBox(p1, p2 Vec3) Box {
	return Box{
		Vec3{lmin(p1.X, p2.X), lmin(p1.Y, p2.Y), lmin(p1.Z, p2.Z)},
		Vec3{lmax(p1.X, p2.X), lmax(p1.Y, p2.Y), lmax(p1.Z, p2.Z)},
	}
}

// Size returns Max - Min.
func (b Box) Size() Vec3 { return Vec3{b.Max.X - b.Min.X, b.Max.Y - b.Min.Y, b.Max.Z - b.Min.Z} }

// Center returns the midpoint.
func (b Box) Center() Vec3 {
	return Vec3{0.5 * (b.Max.X + b.Min.X), 0.5 * (b.Max.Y + b.Min.Y), 0.5 * (b.Max.Z + b.Min.Z)}
}

// Scale returns the largest absolute coordinate of either corner.
func (b Box) Scale() float64 {
	x := lmax(math.Abs(b.Min.X), math.Abs(b.Max.X))
	y := lmax(math.Abs(b.Min.Y), math.Abs(b.Max.Y))
	z := lmax(math.Abs(b.Min.Z), math.Abs(b.Max.Z))
	return lmax(x, lmax(y, z))
}

// Contains reports whether p is inside or on the boundary.
func (b Box) Contains(p Vec3) bool {
	return p.X >= b.Min.X && p.Y >= b.Min.Y && p.Z >= b.Min.Z &&
		b.Max.X >= p.X && b.Max.Y >= p.Y && b.Max.Z >= p.Z
}

// ContainsBox reports whether o lies entirely inside b.
func (b Box) ContainsBox(o Box) bool {
	return o.Min.X >= b.Min.X && o.Min.Y >= b.Min.Y && o.Min.Z >= b.Min.Z &&
		b.Max.X >= o.Max.X && b.Max.Y >= o.Max.Y && b.Max.Z >= o.Max.Z
}

// IncludePoint returns b grown to contain p.
func (b Box) IncludePoint(p Vec3) Box {
	return Box{
		Vec3{lmin(b.Min.X, p.X), lmin(b.Min.Y, p.Y), lmin(b.Min.Z, p.Z)},
		Vec3{lmax(b.Max.X, p.X), lmax(b.Max.Y, p.Y), lmax(b.Max.Z, p.Z)},
	}
}

// Union returns the smallest box containing both b and o.
func (b Box) Union(o Box) Box {
	return Box{
		Vec3{lmin(b.Min.X, o.Min.X), lmin(b.Min.Y, o.Min.Y), lmin(b.Min.Z, o.Min.Z)},
		Vec3{lmax(b.Max.X, o.Max.X), lmax(b.Max.Y, o.Max.Y), lmax(b.Max.Z, o.Max.Z)},
	}
}

// Transform applies m to both corners and re-sorts them. As in Manifold, only
// the two corners are transformed, so the result is not a tight bound under
// rotation.
func (b Box) Transform(m Mat3x4) Box { return NewBox(m.Apply(b.Min), m.Apply(b.Max)) }

// Translate shifts the box.
func (b Box) Translate(v Vec3) Box {
	return Box{
		Vec3{b.Min.X + v.X, b.Min.Y + v.Y, b.Min.Z + v.Z},
		Vec3{b.Max.X + v.X, b.Max.Y + v.Y, b.Max.Z + v.Z},
	}
}

// Mul scales both corners component-wise (manifold_box_mul). Corners are not
// re-sorted, matching Manifold.
func (b Box) Mul(v Vec3) Box {
	return Box{
		Vec3{b.Min.X * v.X, b.Min.Y * v.Y, b.Min.Z * v.Z},
		Vec3{b.Max.X * v.X, b.Max.Y * v.Y, b.Max.Z * v.Z},
	}
}

// Overlaps reports whether the boxes intersect (touching counts).
func (b Box) Overlaps(o Box) bool {
	return b.Min.X <= o.Max.X && b.Min.Y <= o.Max.Y && b.Min.Z <= o.Max.Z &&
		b.Max.X >= o.Min.X && b.Max.Y >= o.Min.Y && b.Max.Z >= o.Min.Z
}

// OverlapsPointXY reports whether p, projected along Z, falls inside the box's
// XY extent (manifold_box_does_overlap_pt).
func (b Box) OverlapsPointXY(p Vec3) bool {
	return p.X <= b.Max.X && p.X >= b.Min.X && p.Y <= b.Max.Y && p.Y >= b.Min.Y
}

// IsFinite reports whether every coordinate is finite.
func (b Box) IsFinite() bool {
	return finite(b.Min.X) && finite(b.Min.Y) && finite(b.Min.Z) &&
		finite(b.Max.X) && finite(b.Max.Y) && finite(b.Max.Z)
}

// Rect is an axis-aligned 2D rectangle, a Go port of Manifold's Rect
// (covering the manifold_rect_* C functions). The zero value is NOT empty in
// the Union sense; use EmptyRect for that.
type Rect struct{ Min, Max Vec2 }

// EmptyRect returns the empty rectangle (min +Inf, max -Inf).
func EmptyRect() Rect {
	inf := math.Inf(1)
	return Rect{Vec2{inf, inf}, Vec2{-inf, -inf}}
}

// NewRect returns the rectangle spanned by two corners, in any order.
func NewRect(a, b Vec2) Rect {
	return Rect{Vec2{lmin(a.X, b.X), lmin(a.Y, b.Y)}, Vec2{lmax(a.X, b.X), lmax(a.Y, b.Y)}}
}

// Size returns Max - Min.
func (r Rect) Size() Vec2 { return Vec2{r.Max.X - r.Min.X, r.Max.Y - r.Min.Y} }

// Area returns the width times the height.
func (r Rect) Area() float64 { s := r.Size(); return s.X * s.Y }

// Scale returns the largest absolute coordinate of either corner.
func (r Rect) Scale() float64 {
	return lmax(lmax(math.Abs(r.Min.X), math.Abs(r.Max.X)), lmax(math.Abs(r.Min.Y), math.Abs(r.Max.Y)))
}

// Center returns the midpoint.
func (r Rect) Center() Vec2 { return Vec2{0.5 * (r.Max.X + r.Min.X), 0.5 * (r.Max.Y + r.Min.Y)} }

// Contains reports whether p is inside or on the boundary.
func (r Rect) Contains(p Vec2) bool {
	return p.X >= r.Min.X && p.Y >= r.Min.Y && r.Max.X >= p.X && r.Max.Y >= p.Y
}

// ContainsRect reports whether o lies entirely inside r.
func (r Rect) ContainsRect(o Rect) bool {
	return o.Min.X >= r.Min.X && o.Min.Y >= r.Min.Y && r.Max.X >= o.Max.X && r.Max.Y >= o.Max.Y
}

// Overlaps reports whether the rectangles intersect (touching counts).
func (r Rect) Overlaps(o Rect) bool {
	return r.Min.X <= o.Max.X && r.Min.Y <= o.Max.Y && r.Max.X >= o.Min.X && r.Max.Y >= o.Min.Y
}

// IsEmpty reports whether the rectangle has no area.
func (r Rect) IsEmpty() bool { return r.Max.Y <= r.Min.Y || r.Max.X <= r.Min.X }

// IsFinite reports whether every coordinate is finite.
func (r Rect) IsFinite() bool {
	return finite(r.Min.X) && finite(r.Min.Y) && finite(r.Max.X) && finite(r.Max.Y)
}

// IncludePoint returns r grown to contain p.
func (r Rect) IncludePoint(p Vec2) Rect {
	return Rect{Vec2{lmin(r.Min.X, p.X), lmin(r.Min.Y, p.Y)}, Vec2{lmax(r.Max.X, p.X), lmax(r.Max.Y, p.Y)}}
}

// Union returns the smallest rectangle containing both.
func (r Rect) Union(o Rect) Rect {
	return Rect{
		Vec2{lmin(r.Min.X, o.Min.X), lmin(r.Min.Y, o.Min.Y)},
		Vec2{lmax(r.Max.X, o.Max.X), lmax(r.Max.Y, o.Max.Y)},
	}
}

// Transform applies m to both corners. Matching Manifold, the corners are not
// re-sorted (unlike Box.Transform).
func (r Rect) Transform(m Mat2x3) Rect { return Rect{m.Apply(r.Min), m.Apply(r.Max)} }

// Translate shifts the rectangle.
func (r Rect) Translate(v Vec2) Rect {
	return Rect{Vec2{r.Min.X + v.X, r.Min.Y + v.Y}, Vec2{r.Max.X + v.X, r.Max.Y + v.Y}}
}

// Mul scales both corners component-wise. Corners are not re-sorted.
func (r Rect) Mul(v Vec2) Rect {
	return Rect{Vec2{r.Min.X * v.X, r.Min.Y * v.Y}, Vec2{r.Max.X * v.X, r.Max.Y * v.Y}}
}

func vec3FromC(v C.ManifoldVec3) Vec3 { return Vec3{float64(v.x), float64(v.y), float64(v.z)} }
func vec2FromC(v C.ManifoldVec2) Vec2 { return Vec2{float64(v.x), float64(v.y)} }

func cbool(b bool) C.int {
	if b {
		return 1
	}
	return 0
}
