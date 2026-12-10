package main

import (
	"context"
	"math"
	"math/rand/v2"

	manifold "github.com/Sparsh-N/go-manifold"
)

// param is one slider. Integer params only accept whole numbers.
type param struct {
	Name    string  `json:"name"`
	Label   string  `json:"label"`
	Min     float64 `json:"min"`
	Max     float64 `json:"max"`
	Step    float64 `json:"step"`
	Default float64 `json:"default"`
	Integer bool    `json:"integer,omitempty"`
}

// model is a parametric solid. Build returns a (possibly still lazy)
// Manifold; the server evaluates it under the request's context.
type model struct {
	Name        string                                                                      `json:"name"`
	Title       string                                                                      `json:"title"`
	Description string                                                                      `json:"description"`
	Params      []param                                                                     `json:"params"`
	Build       func(ctx context.Context, p map[string]float64) (*manifold.Manifold, error) `json:"-"`
}

var models = []*model{vase, gear, cheese, gyroid}

// closer collects intermediate handles so a builder can release them all
// with one defer. The returned result is never added: it shares geometry
// with the intermediates by reference count, so closing them is safe.
type closer []interface{ Close() error }

func (c *closer) add(h interface{ Close() error }) { *c = append(*c, h) }
func (c closer) close() {
	for _, h := range c {
		h.Close()
	}
}

// keep records h for closing and passes err through, for one-line calls.
func keep[T interface{ Close() error }](c *closer) func(T, error) (T, error) {
	return func(h T, err error) (T, error) {
		if err == nil {
			c.add(h)
		}
		return h, err
	}
}

var vase = &model{
	Name:        "vase",
	Title:       "Twisted vase",
	Description: "A wavy 2D profile, offset inward for the wall, extruded with twist and taper, then hollowed out with a Boolean difference.",
	Params: []param{
		{Name: "lobes", Label: "Lobes", Min: 3, Max: 12, Step: 1, Default: 5, Integer: true},
		{Name: "depth", Label: "Lobe depth", Min: 0, Max: 0.35, Step: 0.01, Default: 0.15},
		{Name: "height", Label: "Height", Min: 1, Max: 8, Step: 0.1, Default: 4.5},
		{Name: "twist", Label: "Twist (degrees)", Min: -180, Max: 180, Step: 1, Default: 90},
		{Name: "taper", Label: "Top scale", Min: 0.4, Max: 1.6, Step: 0.01, Default: 0.75},
		{Name: "wall", Label: "Wall thickness", Min: 0.04, Max: 0.4, Step: 0.01, Default: 0.12},
	},
	Build: func(ctx context.Context, p map[string]float64) (*manifold.Manifold, error) {
		var c closer
		defer c.close()
		const radius, n = 1.5, 240
		lobes, depth := p["lobes"], p["depth"]
		outline := make(manifold.SimplePolygon, n)
		for i := range outline {
			a := 2 * math.Pi * float64(i) / n
			r := radius * (1 + depth*math.Cos(lobes*a))
			outline[i] = manifold.Vec2{X: r * math.Cos(a), Y: r * math.Sin(a)}
		}
		outer, err := keep[*manifold.CrossSection](&c)(manifold.CrossSectionOfSimplePolygon(outline, manifold.FillPositive))
		if err != nil {
			return nil, err
		}
		inner, err := keep[*manifold.CrossSection](&c)(outer.Offset(-p["wall"], manifold.JoinRound, 2, 0))
		if err != nil {
			return nil, err
		}
		h, twist := p["height"], p["twist"]
		top := manifold.Vec2{X: p["taper"], Y: p["taper"]}
		slices := 8 + int(math.Abs(twist)/3)
		body, err := keep[*manifold.Manifold](&c)(outer.Extrude(h, slices, twist, top))
		if err != nil {
			return nil, err
		}
		// The cavity is the inner profile extruded identically, raised by
		// the wall thickness to leave a floor; it pokes out of the top,
		// leaving the vase open.
		cavity, err := keep[*manifold.Manifold](&c)(inner.Extrude(h, slices, twist, top))
		if err != nil {
			return nil, err
		}
		raised, err := keep[*manifold.Manifold](&c)(cavity.Translate(0, 0, p["wall"]))
		if err != nil {
			return nil, err
		}
		return body.Difference(raised)
	},
}

var gear = &model{
	Name:        "gear",
	Title:       "Helical gear",
	Description: "A toothed polygon extruded with a twist, minus a bore and a ring of lightening holes, all subtracted in one batch Boolean.",
	Params: []param{
		{Name: "teeth", Label: "Teeth", Min: 8, Max: 48, Step: 1, Default: 20, Integer: true},
		{Name: "helix", Label: "Helix twist (degrees)", Min: -45, Max: 45, Step: 1, Default: 15},
		{Name: "thickness", Label: "Thickness", Min: 0.3, Max: 3, Step: 0.05, Default: 1},
		{Name: "bore", Label: "Bore (fraction)", Min: 0, Max: 0.5, Step: 0.01, Default: 0.2},
		{Name: "holes", Label: "Lightening holes", Min: 0, Max: 10, Step: 1, Default: 5, Integer: true},
	},
	Build: func(ctx context.Context, p map[string]float64) (*manifold.Manifold, error) {
		var c closer
		defer c.close()
		const module = 0.2
		n := int(p["teeth"])
		pitch := module * float64(n) / 2
		tip, root := pitch+module, pitch-1.25*module
		step := 2 * math.Pi / float64(n)
		// Trapezoidal teeth: up a flank, across the tip, down a flank.
		var outline manifold.SimplePolygon
		for i := range n {
			a := float64(i) * step
			for _, pt := range [][2]float64{{root, -0.25}, {tip, -0.12}, {tip, 0.12}, {root, 0.25}} {
				ang := a + pt[1]*step
				outline = append(outline, manifold.Vec2{X: pt[0] * math.Cos(ang), Y: pt[0] * math.Sin(ang)})
			}
		}
		profile, err := keep[*manifold.CrossSection](&c)(manifold.CrossSectionOfSimplePolygon(outline, manifold.FillPositive))
		if err != nil {
			return nil, err
		}
		thick := p["thickness"]
		body, err := keep[*manifold.Manifold](&c)(profile.Extrude(thick, 12, p["helix"], manifold.Vec2{X: 1, Y: 1}))
		if err != nil {
			return nil, err
		}
		parts := []*manifold.Manifold{body}
		// Cutters are taller than the gear so their faces are not coplanar
		// with its top and bottom (Manifold handles coplanar faces, but the
		// result would depend on rounding).
		cutter := func(r, x, y float64) error {
			cyl, err := keep[*manifold.Manifold](&c)(manifold.Cylinder(thick+2, r, r, 48, false))
			if err != nil {
				return err
			}
			moved, err := keep[*manifold.Manifold](&c)(cyl.Translate(x, y, -1))
			if err != nil {
				return err
			}
			parts = append(parts, moved)
			return nil
		}
		boreR := p["bore"] * root
		if boreR > 0 {
			if err := cutter(boreR, 0, 0); err != nil {
				return nil, err
			}
		}
		hub, rim := boreR+0.15*root, 0.72*root
		if holes := int(p["holes"]); holes > 0 && rim-hub > 0.1 {
			mid := (hub + rim) / 2
			r := min(0.85*(rim-hub)/2, 0.8*math.Pi*mid/float64(holes))
			for i := range holes {
				a := 2*math.Pi*float64(i)/float64(holes) + step/2
				if err := cutter(r, mid*math.Cos(a), mid*math.Sin(a)); err != nil {
					return nil, err
				}
			}
		}
		return manifold.BatchBoolean(parts, manifold.Subtract)
	},
}

var cheese = &model{
	Name:        "cheese",
	Title:       "Swiss cheese",
	Description: "A cube minus up to 150 random overlapping spheres in one batch Boolean. Holes may touch, overlap and break the surface; the result stays watertight.",
	Params: []param{
		{Name: "holes", Label: "Holes", Min: 1, Max: 150, Step: 1, Default: 40, Integer: true},
		{Name: "size", Label: "Hole size", Min: 0.05, Max: 0.45, Step: 0.01, Default: 0.2},
		{Name: "seed", Label: "Random seed", Min: 1, Max: 100, Step: 1, Default: 7, Integer: true},
	},
	Build: func(ctx context.Context, p map[string]float64) (*manifold.Manifold, error) {
		var c closer
		defer c.close()
		block, err := keep[*manifold.Manifold](&c)(manifold.Cube(2, 2, 2, true))
		if err != nil {
			return nil, err
		}
		parts := []*manifold.Manifold{block}
		seed := uint64(p["seed"])
		rng := rand.New(rand.NewPCG(seed, seed))
		ball, err := keep[*manifold.Manifold](&c)(manifold.Sphere(1, 32))
		if err != nil {
			return nil, err
		}
		for range int(p["holes"]) {
			r := p["size"] * (0.5 + rng.Float64())
			at := func() float64 { return 2.2*rng.Float64() - 1.1 }
			scaled, err := keep[*manifold.Manifold](&c)(ball.Scale(r, r, r))
			if err != nil {
				return nil, err
			}
			moved, err := keep[*manifold.Manifold](&c)(scaled.Translate(at(), at(), at()))
			if err != nil {
				return nil, err
			}
			parts = append(parts, moved)
		}
		return manifold.BatchBoolean(parts, manifold.Subtract)
	},
}

var gyroid = &model{
	Name:        "gyroid",
	Title:       "Gyroid lattice",
	Description: "A Go signed-distance function meshed with LevelSet. Fine detail takes seconds, so moving a slider cancels the stale build mid-run.",
	Params: []param{
		{Name: "cell", Label: "Cell size", Min: 0.5, Max: 2, Step: 0.05, Default: 1},
		{Name: "thickness", Label: "Sheet thickness", Min: 0.06, Max: 0.4, Step: 0.01, Default: 0.15},
		{Name: "radius", Label: "Ball radius", Min: 0.8, Max: 2, Step: 0.05, Default: 1.5},
		{Name: "edge", Label: "Grid spacing (smaller is finer)", Min: 0.025, Max: 0.1, Step: 0.005, Default: 0.06},
	},
	Build: func(ctx context.Context, p map[string]float64) (*manifold.Manifold, error) {
		k := 2 * math.Pi / p["cell"]
		half, radius := p["thickness"]/2, p["radius"]
		// Positive inside: a gyroid sheet of the given thickness, clipped to
		// a ball. The gyroid function g is not a distance, so its distance is
		// estimated as |g| / |∇g|; without that the sheet would be thinner
		// than the sampling grid at small cell sizes and mostly vanish.
		sdf := func(v manifold.Vec3) float64 {
			sx, cx := math.Sincos(k * v.X)
			sy, cy := math.Sincos(k * v.Y)
			sz, cz := math.Sincos(k * v.Z)
			g := sx*cy + sy*cz + sz*cx
			gx, gy, gz := cx*cy-sz*sx, cy*cz-sx*sy, cz*cx-sy*sz // ∇g / k
			grad := k * math.Sqrt(gx*gx+gy*gy+gz*gz)
			dist := math.Abs(g) / max(grad, 1e-9)
			ball := radius - math.Sqrt(v.X*v.X+v.Y*v.Y+v.Z*v.Z)
			return min(half-dist, ball)
		}
		b := radius + 0.1
		bounds := manifold.NewBox(manifold.Vec3{X: -b, Y: -b, Z: -b}, manifold.Vec3{X: b, Y: b, Z: b})
		// LevelSet is eager, so it is cancelled through an ExecutionContext
		// tied to the request rather than through StatusContext.
		ec := manifold.NewExecutionContextFrom(ctx)
		defer ec.Close()
		return ec.LevelSet(sdf, bounds, p["edge"], 0, -1)
	},
}
