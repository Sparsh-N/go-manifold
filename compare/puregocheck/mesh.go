package main

import (
	"math"
)

// Mesh is the library-neutral indexed triangle mesh used for both fixture
// inputs and (after conversion by an adapter) library outputs.
type Mesh struct {
	V [][3]float64
	T [][3]int
}

// Metrics is the result of the shared mesh check.
type Metrics struct {
	Triangles   int     `json:"triangles"`
	Volume      float64 `json:"volume"`
	BadEdges    int     `json:"bad_edges"`    // edges not shared by exactly two oppositely-oriented triangles
	Degenerate  int     `json:"degenerate"`   // triangles that collapse after welding (excluded from edge check)
	WeldedVerts int     `json:"welded_verts"` // vertex count after welding
	Components  int     `json:"components"`   // edge-connected triangle components
}

const weldTol = 1e-6

// CheckMesh computes triangle count, signed volume (divergence theorem),
// and watertightness after welding vertices within weldTol.
func CheckMesh(m Mesh) Metrics {
	var met Metrics
	met.Triangles = len(m.T)
	for _, t := range m.T {
		a, b, c := m.V[t[0]], m.V[t[1]], m.V[t[2]]
		met.Volume += dot(a, cross(b, c)) / 6
	}

	weld := weldVertices(m.V, weldTol)
	met.WeldedVerts = 0
	seen := map[int]bool{}
	for _, w := range weld {
		if !seen[w] {
			seen[w] = true
			met.WeldedVerts++
		}
	}

	type ekey struct{ a, b int }
	type ecount struct{ fwd, bwd int }
	edges := map[ekey]*ecount{}
	// union-find over triangles for component count (via shared undirected edges)
	parent := make([]int, len(m.T))
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(x int) int {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	edgeTri := map[ekey]int{}
	valid := make([]bool, len(m.T))
	for ti, t := range m.T {
		w := [3]int{weld[t[0]], weld[t[1]], weld[t[2]]}
		if w[0] == w[1] || w[1] == w[2] || w[0] == w[2] {
			met.Degenerate++
			continue
		}
		valid[ti] = true
		for k := 0; k < 3; k++ {
			u, v := w[k], w[(k+1)%3]
			key := ekey{min(u, v), max(u, v)}
			ec := edges[key]
			if ec == nil {
				ec = &ecount{}
				edges[key] = ec
			}
			if u < v {
				ec.fwd++
			} else {
				ec.bwd++
			}
			if other, ok := edgeTri[key]; ok {
				parent[find(ti)] = find(other)
			} else {
				edgeTri[key] = ti
			}
		}
	}
	for _, ec := range edges {
		if !(ec.fwd == 1 && ec.bwd == 1) {
			met.BadEdges++
		}
	}
	roots := map[int]bool{}
	for ti := range m.T {
		if valid[ti] {
			roots[find(ti)] = true
		}
	}
	met.Components = len(roots)
	return met
}

// weldVertices maps each vertex to a representative index; vertices within
// tol (Euclidean) of an earlier representative are merged into it.
func weldVertices(vs [][3]float64, tol float64) []int {
	type cell struct{ x, y, z int64 }
	grid := map[cell][]int{}
	out := make([]int, len(vs))
	for i, p := range vs {
		c := cell{int64(math.Floor(p[0] / tol)), int64(math.Floor(p[1] / tol)), int64(math.Floor(p[2] / tol))}
		rep := -1
	search:
		for dx := int64(-1); dx <= 1; dx++ {
			for dy := int64(-1); dy <= 1; dy++ {
				for dz := int64(-1); dz <= 1; dz++ {
					for _, j := range grid[cell{c.x + dx, c.y + dy, c.z + dz}] {
						q := vs[j]
						d := math.Sqrt((p[0]-q[0])*(p[0]-q[0]) + (p[1]-q[1])*(p[1]-q[1]) + (p[2]-q[2])*(p[2]-q[2]))
						if d <= tol {
							rep = j
							break search
						}
					}
				}
			}
		}
		if rep < 0 {
			rep = i
			grid[c] = append(grid[c], i)
		}
		out[i] = rep
	}
	return out
}

func dot(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func cross(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
func sub(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func unit(a [3]float64) [3]float64 {
	l := math.Sqrt(dot(a, a))
	if l == 0 {
		return a
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

// FaceNormal returns the unit normal of triangle t.
func FaceNormal(m Mesh, t [3]int) [3]float64 {
	return unit(cross(sub(m.V[t[1]], m.V[t[0]]), sub(m.V[t[2]], m.V[t[0]])))
}

// meshBuilder accumulates polygons fan-triangulated into a Mesh (used by adapters).
type meshBuilder struct{ m Mesh }

func (b *meshBuilder) addPolygon(pts [][3]float64) {
	if len(pts) < 3 {
		return
	}
	base := len(b.m.V)
	b.m.V = append(b.m.V, pts...)
	for i := 1; i+1 < len(pts); i++ {
		b.m.T = append(b.m.T, [3]int{base, base + i, base + i + 1})
	}
}
