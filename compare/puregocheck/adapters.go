package main

import (
	"fmt"

	celer "github.com/celer/csg/csg"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	nsgocsg "github.com/nsgo-dev/game/pkg/world3d/csg"
	vib "github.com/vibrantgio/csg"
)

// Adapter runs one boolean op on two fixture meshes and returns a triangle mesh.
type Adapter struct {
	Name string
	Run  func(op string, a, b Mesh) (Mesh, error)
}

var Adapters = []Adapter{
	{Name: "vibrantgio/csg", Run: runVibrant},
	{Name: "nsgo-dev/game csg", Run: runNsgo},
	{Name: "celer/csg", Run: runCeler},
}

// ---- github.com/vibrantgio/csg ----

func toVibrant(m Mesh) *vib.Solid {
	var ps vib.Polygons
	for _, t := range m.T {
		n := FaceNormal(m, t)
		nv := vib.Vector{X: n[0], Y: n[1], Z: n[2]}
		var vs []vib.Vertex
		for _, i := range t {
			p := m.V[i]
			vs = append(vs, vib.Vertex{Pos: vib.Vector{X: p[0], Y: p[1], Z: p[2]}, Normal: nv})
		}
		ps = append(ps, vib.PolygonFromVertices(vs...))
	}
	return vib.SolidFromPolygons(ps)
}

func runVibrant(op string, a, b Mesh) (Mesh, error) {
	sa, sb := toVibrant(a), toVibrant(b)
	var r *vib.Solid
	switch op {
	case "union":
		r = sa.Union(sb)
	case "subtract":
		r = sa.Subtract(sb)
	default:
		return Mesh{}, fmt.Errorf("bad op %q", op)
	}
	var mb meshBuilder
	for _, p := range r.Polygons {
		pts := make([][3]float64, len(p.Vertices))
		for i, v := range p.Vertices {
			pts[i] = [3]float64{v.Pos.X, v.Pos.Y, v.Pos.Z}
		}
		mb.addPolygon(pts)
	}
	return mb.m, nil
}

// ---- github.com/nsgo-dev/game/pkg/world3d/csg (float32 mesh I/O) ----

func toNsgo(m Mesh) (*nsgocsg.Solid, error) {
	var rm render3d.Mesh
	for _, v := range m.V {
		rm.Positions = append(rm.Positions, math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])})
	}
	for _, t := range m.T {
		rm.Indices = append(rm.Indices, uint32(t[0]), uint32(t[1]), uint32(t[2]))
	}
	return nsgocsg.FromMesh(rm, 0)
}

func runNsgo(op string, a, b Mesh) (Mesh, error) {
	sa, err := toNsgo(a)
	if err != nil {
		return Mesh{}, fmt.Errorf("FromMesh(A): %w", err)
	}
	sb, err := toNsgo(b)
	if err != nil {
		return Mesh{}, fmt.Errorf("FromMesh(B): %w", err)
	}
	var r *nsgocsg.Solid
	switch op {
	case "union":
		r, err = sa.Union(sb)
	case "subtract":
		r, err = sa.Subtract(sb)
	default:
		return Mesh{}, fmt.Errorf("bad op %q", op)
	}
	if err != nil {
		return Mesh{}, err
	}
	res := r.ToMesh().Mesh
	var out Mesh
	for _, p := range res.Positions {
		out.V = append(out.V, [3]float64{float64(p.X), float64(p.Y), float64(p.Z)})
	}
	for i := 0; i+2 < len(res.Indices); i += 3 {
		out.T = append(out.T, [3]int{int(res.Indices[i]), int(res.Indices[i+1]), int(res.Indices[i+2])})
	}
	return out, nil
}

// ---- github.com/celer/csg/csg ----

func toCeler(m Mesh) *celer.CSG {
	var ps []*celer.Polygon
	for _, t := range m.T {
		n := FaceNormal(m, t)
		var vs []*celer.Vertex
		for _, i := range t {
			p := m.V[i]
			vs = append(vs, celer.NewVertexFromVectors(&celer.Vector{X: p[0], Y: p[1], Z: p[2]}, &celer.Vector{X: n[0], Y: n[1], Z: n[2]}))
		}
		ps = append(ps, celer.NewPolygonFromVertices(vs))
	}
	return celer.NewCSGFromPolygons(ps)
}

func runCeler(op string, a, b Mesh) (Mesh, error) {
	ca, cb := toCeler(a), toCeler(b)
	var r *celer.CSG
	switch op {
	case "union":
		r = ca.Union(cb)
	case "subtract":
		r = ca.Subtract(cb)
	default:
		return Mesh{}, fmt.Errorf("bad op %q", op)
	}
	var mb meshBuilder
	for _, p := range r.ToPolygons() {
		pts := make([][3]float64, len(p.Vertices))
		for i, v := range p.Vertices {
			pts[i] = [3]float64{v.Position.X, v.Position.Y, v.Position.Z}
		}
		mb.addPolygon(pts)
	}
	return mb.m, nil
}
