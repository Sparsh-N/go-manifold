# go-manifold

Go bindings for [Manifold](https://github.com/elalish/manifold) (via its C API,
`manifoldc`) and a CSG-as-a-service HTTP API built on them.

> Status: the binding covers the whole manifoldc C API (Manifold v3.5.5): all
> 294 functions are either called or covered another way, enforced by
> `TestCAPICoverage`. Next: the sequential HTTP service.

## Binding API

```go
a, err := manifold.Cube(1, 1, 1, false)   // also Sphere, Cylinder, Tetrahedron, Empty
defer a.Close()
b, err := a.Translate(0.5, 0, 0)          // also Rotate (degrees), Scale, Mirror, Transform, Warp
defer b.Close()
u, err := a.Union(b)                      // also Difference, Intersection, Boolean, BatchBoolean
defer u.Close()
err = u.StatusContext(ctx)                // evaluate, cancellable via context.Context
v, err := u.Volume()                      // also SurfaceArea, Genus, BoundingBox, NumTri, ...
mesh, err := u.MeshGL()                   // flat []float32 / []uint32, plus runs, face IDs, tangents
```

| Area | Go API |
|---|---|
| 3D constructors | `Cube`, `Sphere`, `Cylinder`, `Tetrahedron`, `Empty`, `Extrude`, `Revolve`, `LevelSet`(`Seq`), `OfMeshGL`(`64`), `Smooth`(`64`), `HullPoints`, `Compose`, `ReadOBJ` |
| Transforms | `Translate`, `Rotate`, `Scale`, `Mirror`, `Transform` (`Mat3x4`), `Warp` (Go callback) |
| Booleans and cuts | `Union`, `Difference`, `Intersection`, `Boolean`, `BatchBoolean`, `Split`, `SplitByPlane`, `TrimByPlane`, `MinkowskiSum`, `MinkowskiDifference` |
| Hulls | `Hull`, `BatchHull`, `HullPoints` |
| Surface | `SmoothOut`, `SmoothByNormals`, `Refine`, `RefineToLength`, `RefineToTolerance`, `Simplify`, `SetTolerance`, `CalculateNormals`, `CalculateCurvature`, `SetProperties` (Go callback) |
| Queries | `Status`, `IsEmpty`, `Volume`, `SurfaceArea`, `Genus`, `NumVert`/`Edge`/`Tri`/`Prop`/`PropVert`, `Epsilon`, `Tolerance`, `BoundingBox`, `OriginalID`, `MinGap`, `RayCast`, `Slice`, `Project`, `Decompose` |
| Meshes | `MeshGL`, `MeshGL64` (Go structs), `MeshGLWithNormals`, `Merge`, `WriteOBJ`, `ReadMeshGL64OBJ` |
| Cancellation | `StatusContext(ctx)`, `ExecutionContext` (`Cancel`, `Progress`, cancellable `LevelSet`/`OfMeshGL`/`Smooth`), `WithContext` |
| 2D | `CrossSection` (`Square`, `Circle`, from polygons with a `FillRule`; Booleans, hulls, transforms, `Warp`, `Offset`, `Simplify`, `Area`, `Bounds`, `ToPolygons`, `Extrude`, `Revolve`), `Triangulate` |
| Values | `Vec2`, `Vec3`, `Mat3x4`, `Mat2x3`, `Box`, `Rect`, `Polygons` |
| Global | `SetCircularSegments`, `SetMinCircularAngle`, `SetMinCircularEdgeLength`, `ResetToCircularDefaults`, `CircularSegments`, `ReserveIDs` |

Errors are values. `ErrClosed` is for a closed or nil handle, `manifold.Error`
is for Manifold's status codes (`errors.Is(err, manifold.NotManifold)`),
`ErrInvalidArgument` is for input rejected in Go, and `*PanicError` is for a
panicking callback. Nothing panics.

## Layout

| Path | What |
|---|---|
| `manifold/` | Go module: cgo binding over `manifoldc` |
| `scripts/build-manifold.sh` | Clones Manifold v3.5.5 and builds static libs into `third_party/install` |
| `third_party/` | (git-ignored) Manifold source, build tree, install prefix |

## Building

Requirements: Go 1.27 (per `go.mod`; the code needs ≥ 1.24 for
`runtime.AddCleanup` and `testing.B.Loop`), a C/C++ compiler cgo can drive (gcc or clang; **not
MSVC**), CMake ≥ 3.18, Ninja, git.

```sh
./scripts/build-manifold.sh   # ~1 min; fetches Clipper2 at the version Manifold pins
cd manifold && go test ./...
```

On Windows, use MinGW-w64 gcc (e.g. winlibs UCRT build) from Git Bash.
`. scripts/env.sh` puts the toolchain under `~/tools` on PATH. Linux is the
supported/CI platform.

## Design notes

Written as I go; these feed the final write-up.

### Pinned to Manifold v3.5.5 (not master)
Master is 4.0.0-alpha and its C API differs: constructors return owned
pointers, while v3.5.x constructs into caller-allocated memory
(`manifold_alloc_manifold()` + a `void* mem` argument). I pinned the latest
release for stability. A port to 4.0 is mechanical and could be its own
write-up.

### Why Clipper2 is linked even though we only use 3D
The C API requires Manifold's 2D `CrossSection` support, whose default backend
is Clipper2. The alternative backend (`boolean2`) is marked experimental.

### Static linking
`libmanifoldc.a`, `libmanifold.a` and `libClipper2.a` are linked statically, and
on Windows so are `libstdc++` and `libwinpthread` (`-Wl,-Bstatic`), so binaries
depend only on system DLLs.

### Booleans are lazy, and `manifold_status` forces evaluation
Measured on day 1: eight chained unions of 256-segment spheres return in
~0.8 ms total; the first `manifold_status` call on the result takes ~460 ms, and
`volume` afterwards takes ~1.5 ms. Manifold builds an internal CSG tree and
evaluates it on demand. Consequences for the service:

- **Cancellation:** checking `ctx` "between nodes" in Go only helps if each
  node is forced. Better, Manifold itself can stop a running evaluation: see
  "Cancellation" below.
- **Parallelism:** forcing each subtree inside its own goroutine is what makes
  `errgroup` parallelism real. It also gives up Manifold's own whole-tree
  boolean reordering, so this is a trade-off to benchmark, not assume.
- **Caching:** cache *evaluated* handles, or a cache hit just returns an
  unevaluated tree.
- `manifold_status` is the natural forcing call, because it is also the error
  check.

### Ownership: `Close` plus `runtime.AddCleanup`, not `SetFinalizer`
Every function returning a `*Manifold` returns a new handle the caller owns.
`Close` frees it immediately; a cleanup registered with `runtime.AddCleanup`
frees it if it becomes unreachable unclosed. Details that matter:

- **AddCleanup over SetFinalizer.** The plan said `SetFinalizer`. Since Go 1.24
  `AddCleanup` is the recommended replacement: it can't resurrect the object,
  doesn't delay collection by a GC cycle, and returns a handle that `Close`
  cancels with `Stop()`.
- **The cleanup captures only the C pointer**, never the `*Manifold`. Capturing
  the wrapper would keep it reachable and the cleanup would never run.
- **Free exactly once.** `Close` stops the cleanup *before* freeing, then nils
  the pointer, so `Close` is idempotent and the GC can't double-free.
- **`runtime.KeepAlive` after each cgo call.** Without it the wrapper can become
  unreachable while C is still using its pointer, letting the cleanup free
  memory mid-call.
- **The GC can't see C++ memory.** A handle is a small Go object holding
  possibly megabytes of mesh, so the cleanup is a safety net. Long-running code
  (the service) must `Close`.
- **Operands can be closed early.** Manifold's C++ objects share geometry by
  reference count, so closing `a` and `b` before evaluating `a.Union(b)` is
  safe (tested).

Tests check this with a package-internal live-handle counter: `Close` frees
exactly once, closed handles aren't freed again by the GC, and unclosed handles
are freed by the cleanup. A mutation check confirmed the last test fails when the
cleanup doesn't free. This only covers Go-side ownership. A real C-heap leak check
(ASan/Valgrind) is still to do on Linux.

### Concurrency
Distinct handles can be used from different goroutines, including handles that
share a subtree: Manifold guards lazy evaluation with a mutex (`csg_tree.cpp`,
`manifold.cpp`). A test evaluates 8 goroutines against one shared sphere and
compares with sequential results, and it passes under `-race`. `Close` must
not run concurrently with other methods on the same handle.

`CrossSection` and `ExecutionContext` are handles with the same ownership
scheme, and the leak tests cover them too.

### Cancellation
Go can't interrupt a running cgo call, but v3.5.5 can cancel itself:
`ExecutionContext` is checked between sub-Booleans, and inside `LevelSet`,
`Hull`, Minkowski and mesh import. `StatusContext(ctx)` wires that to a
`context.Context`. `context.AfterFunc` calls `Cancel`, and a mutex plus a
done flag make sure a late `Cancel` can't touch the context after it is freed.
The error matches both `manifold.Cancelled` and the context's cause.

**Cancellation poisons the tree** (measured, and documented upstream).
Manifold records `Cancelled` in the shared CSG nodes, so the original handle
and every handle sharing them report `Cancelled` from then on. The service
must never cache a cancelled result and must rebuild from inputs to retry.

### Go callbacks through C
`Warp`, `SetProperties`, `LevelSet`, `CrossSection.Warp` and the OBJ writers
take Go functions. Go pointers can't travel through C's `void* ctx`, so a
`runtime/cgo.Handle` (an integer ID) does. C shims in `callback_shims.go`
convert it to `void*` and pass the `//export`ed Go functions. cgo forbids C
definitions in a file that uses `//export`, so the shims live in their own
file, and static C functions are only visible to that file's Go code, so it
also holds thin Go wrappers.

- **Panics never unwind through C++** (that would crash the process). Each
  exported function recovers, records the first panic, and turns later calls
  into no-ops. The operation then returns `*PanicError` and frees its result.
- **Handles are deleted when the call returns.** I verified in the C++ source
  that every callback runs eagerly. None is stored for lazy evaluation, which
  would make that a use-after-free.
- `SetProperties` hands the callback slices that alias C++ memory
  (`unsafe.Slice`). They're valid only during the call.

### Passing data into C: validation and pinning
manifoldc reads mesh arrays through raw pointers with lengths the caller
supplies, so a short Go slice would be an out-of-bounds read in C. `OfMeshGL`,
`Merge` and `Smooth` check every length invariant in Go first and return
`ErrInvalidArgument`. Index ranges and topology are left to Manifold, which
checks them before using them (verified in `impl.h`) and reports a status.

The mesh options struct holds pointers, and Go memory passed to C may only
contain pointers to *pinned* Go memory, so those slices are pinned with
`runtime.Pinner` for the call. The whole suite passes under
`GOEXPERIMENT=cgocheck2`, which checks every pointer passed to C at run time.

### `Box` and `Rect` are Go ports, tested against C
They're plain values with methods, not C handles. Building them through C
would also be wrong: `manifold_box(min, max)` sorts its corners, which turns an
empty box (+Inf, -Inf) into an infinite one. The ports copy linalg's exact
`min`/`max` semantics, and `types_test.go` compares every operation with the C
functions (`cref.go`) on 2,000 random cases each, with exact equality.

### What the C API can't do
- `OfMeshGL` drops `FaceID`, `RunTransform`, `RunFlags` and `Tolerance`,
  because manifoldc's mesh constructors have no parameters for them. They're
  output-only in this binding.
- Polygons have no bulk accessor, so reading them back costs one cgo call per
  point.
- The circular-resolution settings are unsynchronised globals in Manifold. Set
  them at start-up only.

### Upstream behaviour found while testing (reproduced in plain C)
- `SmoothOut` on a tetrahedron where every edge stays sharp, then `Refine`,
  gives volume 0, and `RefineToTolerance` on it never returns. A small C
  program against the same static library gives the same result, so this is
  Manifold v3.5.5's behaviour, not the binding's. Smoothing a sphere works.
- `HullPoints` with coplanar or too few points returns a flat zero-volume
  result rather than an error or an empty manifold.
- `ReadOBJ` of empty input returns an empty manifold, not an error.
- An explicit `Revolve` segment count divides the given angle, not a full
  turn.

### Coverage
`TestCAPICoverage` parses `manifoldc.h` and fails if any function is neither
called from the binding nor listed, with a reason, as covered another way. The
listed ones are memory plumbing (`*_size`, `destruct_*`), C-vector helpers
replaced by slices, mesh constructors subsumed by `*_w_options`, and `MeshGL`
accessors ported to Go. The count is 244 called and 50 covered another way.
Statement coverage of the package is 97%. The suite passes under `-race`,
`cgocheck2`, and 10 repeated runs.

### cgo
- Test files can't use cgo directly, so tests call Go wrappers. That's why
  `cref.go` exists.
- Mesh extraction makes one cgo call per array: manifoldc `memcpy`s straight
  into a Go-allocated slice, which is legal because the buffer holds no Go
  pointers and C doesn't keep it.

Benchmarks (Ryzen 5 3600, Windows/MinGW, one run, so orders of magnitude only):

| Benchmark | Time/op |
|---|---|
| Bare cgo call (`manifold_get_circular_segments`) | ~45 ns |
| `Volume` on an evaluated cube (2 cgo calls + Manifold's locks) | ~285 ns |
| `Cube` + `Close` | ~7 µs |
| `MeshGL` copy, 8192-triangle sphere (all 10 arrays) | ~74 µs |
