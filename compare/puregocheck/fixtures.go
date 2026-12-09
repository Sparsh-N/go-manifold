package main

import "math"

// Fixture is one boolean test case.
type Fixture struct {
	Name     string
	Op       string // "union" or "subtract"
	A, B     Mesh
	Expected float64
	Note     string
}

// Box returns an axis-aligned box [lo,hi] as 12 outward-facing triangles.
func Box(lo, hi [3]float64) Mesh {
	var m Mesh
	for i := 0; i < 8; i++ {
		x, y, z := lo[0], lo[1], lo[2]
		if i&1 != 0 {
			x = hi[0]
		}
		if i&2 != 0 {
			y = hi[1]
		}
		if i&4 != 0 {
			z = hi[2]
		}
		m.V = append(m.V, [3]float64{x, y, z})
	}
	quads := [][4]int{
		{0, 2, 3, 1}, // z-
		{4, 5, 7, 6}, // z+
		{0, 1, 5, 4}, // y-
		{2, 6, 7, 3}, // y+
		{0, 4, 6, 2}, // x-
		{1, 3, 7, 5}, // x+
	}
	for _, q := range quads {
		m.T = append(m.T, [3]int{q[0], q[1], q[2]}, [3]int{q[0], q[2], q[3]})
	}
	return m
}

// Cylinder about z, centred at origin, vertices at angles 2*pi*k/seg.
func Cylinder(r, h float64, seg int) Mesh {
	var m Mesh
	z0, z1 := -h/2, h/2
	for k := 0; k < seg; k++ {
		a := 2 * math.Pi * float64(k) / float64(seg)
		c, s := math.Cos(a), math.Sin(a)
		m.V = append(m.V, [3]float64{r * c, r * s, z0}, [3]float64{r * c, r * s, z1})
	}
	cb := len(m.V)
	m.V = append(m.V, [3]float64{0, 0, z0}, [3]float64{0, 0, z1})
	for k := 0; k < seg; k++ {
		n := (k + 1) % seg
		b0, t0, b1, t1 := 2*k, 2*k+1, 2*n, 2*n+1
		m.T = append(m.T, [3]int{b0, b1, t1}, [3]int{b0, t1, t0})
		m.T = append(m.T, [3]int{cb, b1, b0})     // bottom cap faces -z
		m.T = append(m.T, [3]int{cb + 1, t0, t1}) // top cap faces +z
	}
	return m
}

// UVSphere of radius r with seg longitudes and rings latitude bands.
func UVSphere(r float64, seg, rings int) Mesh {
	var m Mesh
	m.V = append(m.V, [3]float64{0, 0, r}) // north pole = 0
	for i := 1; i < rings; i++ {
		phi := math.Pi * float64(i) / float64(rings)
		for k := 0; k < seg; k++ {
			th := 2 * math.Pi * float64(k) / float64(seg)
			m.V = append(m.V, [3]float64{r * math.Sin(phi) * math.Cos(th), r * math.Sin(phi) * math.Sin(th), r * math.Cos(phi)})
		}
	}
	south := len(m.V)
	m.V = append(m.V, [3]float64{0, 0, -r})
	idx := func(i, k int) int { return 1 + (i-1)*seg + (k % seg) }
	for k := 0; k < seg; k++ {
		m.T = append(m.T, [3]int{0, idx(1, k), idx(1, k+1)})
		m.T = append(m.T, [3]int{south, idx(rings-1, k+1), idx(rings-1, k)})
	}
	for i := 1; i < rings-1; i++ {
		for k := 0; k < seg; k++ {
			a, b, c, d := idx(i, k), idx(i+1, k), idx(i+1, k+1), idx(i, k+1)
			m.T = append(m.T, [3]int{a, b, c}, [3]int{a, c, d})
		}
	}
	return m
}

// Rotate rotates every vertex by angle rad about the (normalised) axis.
func Rotate(m Mesh, axis [3]float64, rad float64) Mesh {
	k := unit(axis)
	c, s := math.Cos(rad), math.Sin(rad)
	out := Mesh{T: m.T, V: make([][3]float64, len(m.V))}
	for i, v := range m.V {
		kv := cross(k, v)
		kd := dot(k, v)
		for j := 0; j < 3; j++ {
			out.V[i][j] = v[j]*c + kv[j]*s + k[j]*kd*(1-c)
		}
	}
	return out
}

const cylSegments = 32

// polygonCylinderMinusQuadrant: the 32-gon has vertices on both axes, so the
// cube [0,1]x[0,1]x[-.5,.5] removes exactly 8 of 32 wedges.
func polygonCylinderMinusQuadrant() float64 {
	n := float64(cylSegments)
	area := n / 2 * 0.25 * math.Sin(2*math.Pi/n)
	return area * 0.75 * 1.0
}

func Fixtures() []Fixture {
	unit := Box([3]float64{0, 0, 0}, [3]float64{1, 1, 1})
	sphere := UVSphere(1, 32, 16)
	return []Fixture{
		{Name: "a_overlap_union", Op: "union", A: unit, B: Box([3]float64{0.5, 0, 0}, [3]float64{1.5, 1, 1}), Expected: 1.5},
		{Name: "b_coplanar_subtract", Op: "subtract", A: unit, B: Box([3]float64{0.5, 0, 0}, [3]float64{1.5, 1, 1}), Expected: 0.5},
		{Name: "c_face_touch_union", Op: "union", A: unit, B: Box([3]float64{1, 0, 0}, [3]float64{2, 1, 1}), Expected: 2.0},
		{Name: "d_edge_touch_union", Op: "union", A: unit, B: Box([3]float64{1, 1, 0}, [3]float64{2, 2, 1}), Expected: 2.0,
			Note: "shared edge x=1,y=1 is inherently non-manifold if welded into one shell"},
		{Name: "e1_identical_union", Op: "union", A: unit, B: unit, Expected: 1.0},
		{Name: "e2_identical_subtract", Op: "subtract", A: unit, B: unit, Expected: 0.0},
		{Name: "f_cyl_minus_cube", Op: "subtract", A: Cylinder(0.5, 1, cylSegments),
			B: Box([3]float64{0, 0, -0.5}, [3]float64{1, 1, 0.5}), Expected: polygonCylinderMinusQuadrant(),
			Note: "cube z faces are coplanar with cylinder caps"},
		{Name: "g_sphere_minus_rot", Op: "subtract", A: sphere, B: Rotate(sphere, [3]float64{1, 2, 3}, 1e-7), Expected: 0.0,
			Note: "UV sphere 32x16 (960 tris), rotated 1e-7 rad about (1,2,3)"},
		// Supplementary diagnostics (not in the original fixture list):
		{Name: "s1_sphere_minus_self", Op: "subtract", A: sphere, B: sphere, Expected: 0.0,
			Note: "supplementary: same 32x16 sphere, zero rotation"},
		{Name: "s2_small_sphere_minus_rot", Op: "subtract", A: UVSphere(1, 12, 6), B: Rotate(UVSphere(1, 12, 6), [3]float64{1, 2, 3}, 1e-7), Expected: 0.0,
			Note: "supplementary: coarse 12x6 sphere (120 tris), 1e-7 rad"},
		{Name: "s3_sphere_minus_shifted", Op: "subtract", A: sphere, B: Translate(sphere, [3]float64{0.5, 0.3, 0.2}), Expected: math.NaN(),
			Note: "supplementary: non-degenerate 960-tri sphere pair; no analytic expectation, compare across libs"},
	}
}

// Translate offsets every vertex by d.
func Translate(m Mesh, d [3]float64) Mesh {
	out := Mesh{T: m.T, V: make([][3]float64, len(m.V))}
	for i, v := range m.V {
		out.V[i] = [3]float64{v[0] + d[0], v[1] + d[1], v[2] + d[2]}
	}
	return out
}
