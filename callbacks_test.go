package manifold

import (
	"errors"
	"math"
	"sync"
	"testing"
)

func sphereSDF(p Vec3) float64 { return 1 - math.Sqrt(p.X*p.X+p.Y*p.Y+p.Z*p.Z) }

var sdfBounds = Box{Vec3{-1.2, -1.2, -1.2}, Vec3{1.2, 1.2, 1.2}}

func TestWarp(t *testing.T) {
	c := cube(t)
	calls := 0
	w := own(t)(c.Warp(func(v Vec3) Vec3 {
		calls++
		return Vec3{2 * v.X, 3 * v.Y, v.Z + 1}
	}))
	if calls != 8 {
		t.Errorf("warp called %d times, want once per vertex (8)", calls)
	}
	assertBox(t, bbox(t, w), Vec3{0, 0, 1}, Vec3{2, 3, 2})
	if v := volume(t, w); !near(v, 6, 1e-12) {
		t.Errorf("warped volume = %v", v)
	}
	if _, err := c.Warp(nil); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("nil func: %v", err)
	}
}

func TestCallbackPanicsBecomeErrors(t *testing.T) {
	base := liveHandles.Load()
	c := cube(t)
	cs := Square(1, 1, false)
	defer cs.Close()

	var pe *PanicError
	_, err := c.Warp(func(Vec3) Vec3 { panic("boom") })
	if !errors.As(err, &pe) || pe.Value != "boom" || pe.Op != "Warp" {
		t.Errorf("Warp: err = %#v", err)
	}
	_, err = cs.Warp(func(Vec2) Vec2 { panic("boom2") })
	if !errors.As(err, &pe) || pe.Value != "boom2" {
		t.Errorf("CrossSection.Warp: err = %#v", err)
	}
	_, err = LevelSet(func(Vec3) float64 { panic("sdf") }, sdfBounds, 0.2, 0, -1)
	if !errors.As(err, &pe) || pe.Value != "sdf" {
		t.Errorf("LevelSet: err = %#v", err)
	}
	_, err = c.SetProperties(1, func([]float64, Vec3, []float64) { panic("props") })
	if !errors.As(err, &pe) || pe.Value != "props" {
		t.Errorf("SetProperties: err = %#v", err)
	}
	// A panic part-way through: the first call succeeds, a later one panics.
	n := 0
	_, err = c.Warp(func(v Vec3) Vec3 {
		if n++; n == 5 {
			panic(errors.New("fifth"))
		}
		return v
	})
	if !errors.As(err, &pe) {
		t.Errorf("late panic: err = %v", err)
	}
	if n != 5 {
		t.Errorf("callback ran %d times; calls after the panic should be skipped", n)
	}
	// Results of failed calls are freed, not leaked. (c and cs are still open.)
	if got := liveHandles.Load(); got != base+2 {
		t.Errorf("live handles = %d, want %d", got, base+2)
	}
}

func TestSetProperties(t *testing.T) {
	c := cube(t)
	withX := own(t)(c.SetProperties(1, func(newProp []float64, pos Vec3, oldProp []float64) {
		if len(oldProp) != 0 {
			panic("cube should have no old properties")
		}
		newProp[0] = pos.X
	}))
	if np := must[int](t)(withX.NumProp()); np != 1 {
		t.Fatalf("NumProp = %d", np)
	}
	// Second pass sees the first pass's values as oldProp.
	both := own(t)(withX.SetProperties(2, func(newProp []float64, pos Vec3, oldProp []float64) {
		if len(oldProp) != 1 || oldProp[0] != pos.X {
			panic("old property mismatch")
		}
		newProp[0], newProp[1] = oldProp[0], pos.Z*10
	}))
	mesh := must[*MeshGL](t)(both.MeshGL())
	if mesh.NumProp != 5 {
		t.Fatalf("mesh NumProp = %d, want 5", mesh.NumProp)
	}
	for v := range mesh.NumVert() {
		p := mesh.VertProperties[5*v : 5*v+5]
		if p[3] != p[0] || p[4] != 10*p[2] {
			t.Fatalf("vertex %d properties = %v", v, p)
		}
	}
	if _, err := c.SetProperties(-1, func([]float64, Vec3, []float64) {}); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("negative numProp: %v", err)
	}
}

func TestLevelSet(t *testing.T) {
	want := 4.0 / 3 * math.Pi
	for name, f := range map[string]func(func(Vec3) float64, Box, float64, float64, float64) (*Manifold, error){
		"LevelSet": LevelSet, "LevelSetSeq": LevelSetSeq,
	} {
		m := own(t)(f(sphereSDF, sdfBounds, 0.1, 0, -1))
		if v := volume(t, m); !near(v, want, 0.03*want) {
			t.Errorf("%s volume = %v, want ≈ %v", name, v, want)
		}
		if g := must[int](t)(m.Genus()); g != 0 {
			t.Errorf("%s genus = %d", name, g)
		}
	}
	// level shifts the surface: sdf = 0.5 is the radius-0.5 sphere.
	small := own(t)(LevelSet(sphereSDF, sdfBounds, 0.05, 0.5, -1))
	if v, w := volume(t, small), want/8; !near(v, w, 0.03*w) {
		t.Errorf("level 0.5 volume = %v, want ≈ %v", v, w)
	}
	for name, args := range map[string]struct {
		b  Box
		el float64
	}{
		"empty bounds":    {EmptyBox(), 0.1},
		"zero edge":       {sdfBounds, 0},
		"NaN edge length": {sdfBounds, math.NaN()},
	} {
		if _, err := LevelSet(sphereSDF, args.b, args.el, 0, -1); !errors.Is(err, ErrInvalidArgument) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestCallbacksConcurrently(t *testing.T) {
	// Each goroutine has its own callback handle; run under -race.
	var wg sync.WaitGroup
	errs := make([]error, 8)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, err := Cube(1, 1, 1, false)
			if err != nil {
				errs[i] = err
				return
			}
			defer c.Close()
			k := float64(i + 1)
			w, err := c.Warp(func(v Vec3) Vec3 { return Vec3{v.X * k, v.Y, v.Z} })
			if err != nil {
				errs[i] = err
				return
			}
			defer w.Close()
			v, err := w.Volume()
			if err == nil && !near(v, k, 1e-12) {
				err = errors.New("wrong volume")
			}
			errs[i] = err
		}()
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Errorf("goroutine %d: %v", i, err)
		}
	}
}
