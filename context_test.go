package manifold

import (
	"context"
	"errors"
	"math"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// heavyTree returns a lazy union of many overlapping spheres that takes long
// enough to evaluate (tens of milliseconds or more) for cancellation to land.
func heavyTree(t *testing.T) *Manifold {
	t.Helper()
	tree := own(t)(Sphere(1, 96))
	for i := 1; i < 40; i++ {
		s := own(t)(own(t)(Sphere(1, 96)).Translate(float64(i)*0.3, 0, 0))
		tree = own(t)(tree.Union(s))
	}
	return tree
}

func TestExecutionContextBasics(t *testing.T) {
	ec := NewExecutionContext()
	defer ec.Close()
	if c := must[bool](t)(ec.Cancelled()); c {
		t.Error("new context is cancelled")
	}
	if p := must[float64](t)(ec.Progress()); p != 1 {
		t.Errorf("idle progress = %v, want 1", p)
	}
	if err := ec.Cancel(); err != nil {
		t.Fatal(err)
	}
	if c := must[bool](t)(ec.Cancelled()); !c {
		t.Error("Cancel did not stick")
	}
	ec.Close()
	ec.Close()
	if err := ec.Cancel(); !errors.Is(err, ErrClosed) {
		t.Errorf("Cancel after Close: %v", err)
	}
	if _, err := ec.Progress(); !errors.Is(err, ErrClosed) {
		t.Errorf("Progress after Close: %v", err)
	}
}

func TestWithContextCancelledBeforeStatus(t *testing.T) {
	a := cube(t)
	b := own(t)(cube(t).Translate(0.5, 0, 0))
	ec := NewExecutionContext()
	defer ec.Close()
	ec.Cancel()
	w := own(t)(own(t)(a.Union(b)).WithContext(ec))
	if err := w.Status(); !errors.Is(err, Cancelled) {
		t.Errorf("Status with cancelled context = %v, want Cancelled", err)
	}
	// Eager ops observe the context too.
	if err := own(t)(own(t)(a.WithContext(ec)).Hull()).Status(); !errors.Is(err, Cancelled) {
		t.Errorf("Hull with cancelled context = %v, want Cancelled", err)
	}
}

func TestStatusContext(t *testing.T) {
	t.Run("completes", func(t *testing.T) {
		u := own(t)(cube(t).Union(own(t)(cube(t).Translate(0.5, 0, 0))))
		if err := u.StatusContext(context.Background()); err != nil {
			t.Fatal(err)
		}
		if v := volume(t, u); !near(v, 1.5, 1e-12) {
			t.Errorf("volume = %v", v)
		}
	})
	t.Run("already cancelled", func(t *testing.T) {
		ctx, cancel := context.WithCancelCause(context.Background())
		why := errors.New("client went away")
		cancel(why)
		u := own(t)(cube(t).Union(cube(t)))
		err := u.StatusContext(ctx)
		if !errors.Is(err, Cancelled) || !errors.Is(err, why) {
			t.Errorf("err = %v, want Cancelled and the cause", err)
		}
		// Nothing was evaluated, so the manifold is still usable.
		if err := u.Status(); err != nil {
			t.Errorf("Status after pre-cancelled StatusContext = %v", err)
		}
	})
	t.Run("cancelled mid-evaluation poisons the tree", func(t *testing.T) {
		tree := heavyTree(t)
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Millisecond)
		defer cancel()
		err := tree.StatusContext(ctx)
		if err == nil {
			t.Skip("evaluation finished before the deadline on this machine")
		}
		if !errors.Is(err, Cancelled) || !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("err = %v", err)
		}
		// Documented behaviour: the shared tree stays Cancelled.
		if err := tree.Status(); !errors.Is(err, Cancelled) {
			t.Errorf("tree.Status after cancel = %v, want Cancelled", err)
		}
	})
	t.Run("closed", func(t *testing.T) {
		var m *Manifold
		if err := m.StatusContext(context.Background()); !errors.Is(err, ErrClosed) {
			t.Errorf("err = %v", err)
		}
	})
}

func TestExecutionContextFactories(t *testing.T) {
	ec := NewExecutionContext()
	defer ec.Close()
	m := own(t)(ec.LevelSet(sphereSDF, sdfBounds, 0.2, 0, -1))
	if err := m.Status(); err != nil {
		t.Fatal(err)
	}
	if p := must[float64](t)(ec.Progress()); p != 1 {
		t.Errorf("progress after LevelSet = %v, want 1", p)
	}
	own(t)(ec.LevelSetSeq(sphereSDF, sdfBounds, 0.2, 0, -1))
	mesh := must[*MeshGL](t)(cube(t).MeshGL())
	if v := volume(t, own(t)(ec.OfMeshGL(mesh))); v != 1 {
		t.Errorf("OfMeshGL volume = %v", v)
	}
	mesh64 := must[*MeshGL64](t)(cube(t).MeshGL64())
	if v := volume(t, own(t)(ec.OfMeshGL64(mesh64))); v != 1 {
		t.Errorf("OfMeshGL64 volume = %v", v)
	}
	tet := must[*MeshGL](t)(own(t)(Tetrahedron(), nil).MeshGL())
	own(t)(ec.Smooth(tet, nil))
	tet64 := must[*MeshGL64](t)(own(t)(Tetrahedron(), nil).MeshGL64())
	own(t)(ec.Smooth64(tet64, nil))

	// Cancelling from inside the SDF: the level set stops at its next phase
	// check, deterministically.
	ec2 := NewExecutionContext()
	defer ec2.Close()
	_, err := ec2.LevelSet(func(p Vec3) float64 { ec2.Cancel(); return sphereSDF(p) }, sdfBounds, 0.1, 0, -1)
	if !errors.Is(err, Cancelled) {
		t.Errorf("LevelSet cancelled mid-run: err = %v, want Cancelled", err)
	}
	// A cancelled context stays cancelled for every later use.
	if _, err := ec2.OfMeshGL(mesh); !errors.Is(err, Cancelled) {
		t.Errorf("OfMeshGL on cancelled context: %v", err)
	}
	if _, err := ec2.Smooth(tet, nil); !errors.Is(err, Cancelled) {
		t.Errorf("Smooth on cancelled context: %v", err)
	}
}

func TestNewHandleTypesFreeExactlyOnce(t *testing.T) {
	base := liveHandles.Load()
	func() {
		for range 20 {
			Square(1, 1, false)
			NewExecutionContext()
		}
	}()
	cs := Circle(1, 16)
	ec := NewExecutionContext()
	cs.Close()
	cs.Close()
	ec.Close()
	ec.Close()
	deadline := time.Now().Add(10 * time.Second)
	for liveHandles.Load() != base {
		if time.Now().After(deadline) {
			t.Fatalf("live = %d, want %d", liveHandles.Load(), base)
		}
		runtimeGC()
	}
}

func TestClosedExecutionContextAndErrorStrings(t *testing.T) {
	ec := NewExecutionContext()
	ec.Close()
	mesh := must[*MeshGL](t)(cube(t).MeshGL())
	mesh64 := must[*MeshGL64](t)(cube(t).MeshGL64())
	if mesh64.NumRun() != 1 || mesh.NumRun() != 1 {
		t.Errorf("NumRun: %d, %d", mesh.NumRun(), mesh64.NumRun())
	}
	calls := map[string]func() error{
		"Cancelled":   func() error { _, err := ec.Cancelled(); return err },
		"WithContext": func() error { _, err := cube(t).WithContext(ec); return err },
		"OfMeshGL":    func() error { _, err := ec.OfMeshGL(mesh); return err },
		"OfMeshGL64":  func() error { _, err := ec.OfMeshGL64(mesh64); return err },
		"Smooth":      func() error { _, err := ec.Smooth(mesh, nil); return err },
		"Smooth64":    func() error { _, err := ec.Smooth64(mesh64, nil); return err },
		"LevelSet":    func() error { _, err := ec.LevelSet(sphereSDF, sdfBounds, 0.2, 0, -1); return err },
	}
	for name, call := range calls {
		if err := call(); !errors.Is(err, ErrClosed) {
			t.Errorf("%s: err = %v, want ErrClosed", name, err)
		}
	}

	if got := (&PanicError{Op: "Warp", Value: "boom"}).Error(); got != "manifold: Warp: callback panicked: boom" {
		t.Errorf("PanicError = %q", got)
	}
	if got := Error(999).Error(); got != "manifold: unknown error 999" {
		t.Errorf("unknown Error = %q", got)
	}
	if got := errInvalidArg("Op", "bad").Error(); got != "manifold: Op: bad: manifold: invalid argument" {
		t.Errorf("invalid arg = %q", got)
	}
}

func TestNewExecutionContextFrom(t *testing.T) {
	sphereSDF := func(p Vec3) float64 { return 1 - math.Sqrt(p.X*p.X+p.Y*p.Y+p.Z*p.Z) }
	bounds := NewBox(Vec3{-1.1, -1.1, -1.1}, Vec3{1.1, 1.1, 1.1})

	t.Run("live context does not cancel", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		ec := NewExecutionContextFrom(ctx)
		defer ec.Close()
		m := own(t)(ec.LevelSet(sphereSDF, bounds, 0.1, 0, -1))
		if v := volume(t, m); !near(v, 4*math.Pi/3, 0.05) {
			t.Fatalf("volume = %v", v)
		}
	})

	t.Run("already cancelled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		ec := NewExecutionContextFrom(ctx)
		defer ec.Close()
		if c := must[bool](t)(ec.Cancelled()); !c {
			t.Fatal("context created from a cancelled ctx is not cancelled")
		}
		if _, err := ec.LevelSet(sphereSDF, bounds, 0.1, 0, -1); !errors.Is(err, Cancelled) {
			t.Fatalf("err = %v, want Cancelled", err)
		}
	})

	t.Run("cancelled mid-run", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		ec := NewExecutionContextFrom(ctx)
		defer ec.Close()
		var calls atomic.Int64
		slow := func(p Vec3) float64 {
			if calls.Add(1) == 1000 {
				cancel()
			}
			return sphereSDF(p)
		}
		// A fine grid: hundreds of thousands of samples if not cancelled.
		start := time.Now()
		_, err := ec.LevelSetSeq(slow, bounds, 0.01, 0, -1)
		if !errors.Is(err, Cancelled) {
			t.Fatalf("err = %v after %d samples, want Cancelled", err, calls.Load())
		}
		t.Logf("stopped after %d of ~%d samples in %v", calls.Load(), 220*220*220, time.Since(start))
	})

	t.Run("close stops watching", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		ec := NewExecutionContextFrom(ctx)
		ec.Close()
		cancel() // must not touch the freed context
		if err := ec.Cancel(); !errors.Is(err, ErrClosed) {
			t.Fatalf("Cancel after Close: %v, want ErrClosed", err)
		}
	})
}

func TestExecutionContextCancelRacesClose(t *testing.T) {
	// Run under -race: Cancel, Cancelled and Progress from other goroutines
	// must be safe against Close, returning ErrClosed once it has run.
	base := liveHandles.Load()
	for range 200 {
		ctx, cancel := context.WithCancel(context.Background())
		ec := NewExecutionContextFrom(ctx)
		var wg sync.WaitGroup
		for i := range 3 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				var err error
				switch i {
				case 0:
					err = ec.Cancel()
				case 1:
					_, err = ec.Cancelled()
				case 2:
					_, err = ec.Progress()
				}
				if err != nil && !errors.Is(err, ErrClosed) {
					t.Errorf("unexpected error %v", err)
				}
			}()
		}
		go cancel()
		ec.Close()
		wg.Wait()
		cancel()
	}
	if got := liveHandles.Load(); got != base {
		t.Fatalf("live handles = %d, want %d", got, base)
	}
}
