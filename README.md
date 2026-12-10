# go-manifold

Go bindings for [Manifold](https://github.com/elalish/manifold), a fast and
robust library for constructive solid geometry (CSG) on triangle meshes.
Manifold's Booleans always produce watertight output from watertight input,
including on coplanar faces and touching edges, the cases where simpler CSG
libraries break.

The package wraps Manifold's **entire C API** (v3.5.5): 3D solids, 2D cross
sections, Booleans, hulls, Minkowski sums, extrusion and revolution,
signed-distance level sets, smoothing, ray casts, mesh import and export
(MeshGL, OBJ, STL) and `context.Context` cancellation. Manifold's C++ source is
bundled, so `go get` is all it takes; there is no CMake step.

![The demo app: a twisted vase built from a 2D profile, rendered in the browser](docs/demo.png)

## Install

```sh
go get github.com/Sparsh-N/go-manifold
```

The package uses cgo, so it needs `CGO_ENABLED=1` and a C++17 compiler cgo can
drive:

| OS | Compiler |
|---|---|
| Linux | gcc/g++ or clang (`apt install build-essential`) |
| macOS | Xcode command-line tools (`xcode-select --install`) |
| Windows | MinGW-w64 gcc, e.g. [MSYS2](https://www.msys2.org/) (`pacman -S mingw-w64-ucrt-x86_64-gcc`) or [winlibs](https://winlibs.com/). cgo cannot use MSVC. |

The first build compiles about 15,000 lines of bundled C++ (about 30 seconds);
the Go build cache makes later builds instant. Windows binaries are linked
statically and need no MinGW DLLs at run time.

Requires Go 1.24 or later.

## Quick start

```go
package main

import (
	"fmt"
	"log"
	"os"

	manifold "github.com/Sparsh-N/go-manifold"
)

func main() {
	cube, err := manifold.Cube(2, 2, 2, true)
	if err != nil {
		log.Fatal(err)
	}
	defer cube.Close()
	sphere, err := manifold.Sphere(1.3, 96)
	if err != nil {
		log.Fatal(err)
	}
	defer sphere.Close()

	shell, err := cube.Difference(sphere) // lazy: evaluated on first use
	if err != nil {
		log.Fatal(err)
	}
	defer shell.Close()

	vol, err := shell.Volume()
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("volume %.3f\n", vol)

	f, err := os.Create("shell.stl")
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	if err := shell.WriteSTL(f); err != nil {
		log.Fatal(err)
	}
}
```

`go doc github.com/Sparsh-N/go-manifold` has the full reference. The runnable
examples in [`example_test.go`](example_test.go) cover 2D extrusion and
revolution, STL round trips, level sets, mesh access and cancellation.

## The essentials

- **Handles.** `Manifold`, `CrossSection` and `ExecutionContext` wrap C++
  objects. Every operation returns a new handle and never modifies its
  receiver. `Close` frees C++ memory immediately; unclosed handles are freed by
  the garbage collector, but it cannot see how much C++ memory they hold, so
  long-running programs should `Close`. Closing a handle never invalidates
  handles derived from it.
- **Laziness.** Booleans and transforms are cheap: Manifold builds a tree and
  evaluates it on first use. Queries (`Volume`, `MeshGL`, ...) return any
  evaluation error. `Status` evaluates explicitly.
- **Errors, not panics.** `ErrClosed` (closed or nil handle), `manifold.Error`
  values for Manifold's status codes (`errors.Is(err, manifold.NotManifold)`),
  `ErrInvalidArgument` (input rejected before reaching C) and `*PanicError`
  (a panic in a Go callback).
- **Cancellation.** `m.StatusContext(ctx)` evaluates under a context; for eager
  operations (`LevelSet`, `OfMeshGL`, `Smooth`), use
  `NewExecutionContextFrom(ctx)`. A cancelled tree stays cancelled: rebuild it
  from its inputs.
- **Concurrency.** Handles may be used from many goroutines, even when they
  share geometry. Don't `Close` a handle another goroutine is using.

## API overview

| Area | Go API |
|---|---|
| 3D constructors | `Cube`, `Sphere`, `Cylinder`, `Tetrahedron`, `Empty`, `Extrude`, `Revolve`, `LevelSet`(`Seq`), `OfMeshGL`(`64`), `Smooth`(`64`), `HullPoints`, `Compose`, `ReadOBJ` |
| Transforms | `Translate`, `Rotate`, `Scale`, `Mirror`, `Transform` (`Mat3x4`), `Warp` (Go callback) |
| Booleans and cuts | `Union`, `Difference`, `Intersection`, `Boolean`, `BatchBoolean`, `Split`, `SplitByPlane`, `TrimByPlane`, `MinkowskiSum`, `MinkowskiDifference` |
| Hulls | `Hull`, `BatchHull`, `HullPoints` |
| Surface | `SmoothOut`, `SmoothByNormals`, `Refine`, `RefineToLength`, `RefineToTolerance`, `Simplify`, `SetTolerance`, `CalculateNormals`, `CalculateCurvature`, `SetProperties` (Go callback) |
| Queries | `Status`, `IsEmpty`, `Volume`, `SurfaceArea`, `Genus`, `NumVert`/`Edge`/`Tri`/`Prop`/`PropVert`, `Epsilon`, `Tolerance`, `BoundingBox`, `OriginalID`, `MinGap`, `RayCast`, `Slice`, `Project`, `Decompose` |
| Meshes and files | `MeshGL`, `MeshGL64` (plain Go structs), `MeshGLWithNormals`, `Merge`, `WriteSTL`, `ReadSTL` (binary and ASCII), `WriteOBJ`, `ReadOBJ`, `ReadMeshGL64OBJ` |
| Cancellation | `StatusContext(ctx)`, `NewExecutionContextFrom(ctx)`, `ExecutionContext` (`Cancel`, `Progress`, cancellable `LevelSet`/`OfMeshGL`/`Smooth`), `WithContext` |
| 2D | `CrossSection` (`Square`, `Circle`, from polygons with a `FillRule`; Booleans, hulls, transforms, `Warp`, `Offset`, `Simplify`, `Area`, `Bounds`, `ToPolygons`, `Extrude`, `Revolve`), `Triangulate` |
| Values | `Vec2`, `Vec3`, `Mat3x4`, `Mat2x3`, `Box`, `Rect`, `Polygons` |
| Global settings | `SetCircularSegments`, `SetMinCircularAngle`, `SetMinCircularEdgeLength`, `ResetToCircularDefaults`, `CircularSegments`, `ReserveIDs` |

## Demo app

[`cmd/manifold-demo`](cmd/manifold-demo) is a small web app built on the
package: four parametric models with sliders, rebuilt by a Go server on every
change and drawn in the browser with three.js, each downloadable as STL.

```sh
go run ./cmd/manifold-demo     # then open http://localhost:8080
```

| Model | What it exercises |
|---|---|
| Twisted vase | A polar 2D profile, `Offset` for the wall, twisted and tapered `Extrude`, `Difference` |
| Helical gear | Polygon teeth, helical `Extrude`, one `BatchBoolean` subtracting the bore and holes |
| Swiss cheese | `BatchBoolean` of up to 150 random spheres: touching, overlapping and internal voids |
| Gyroid lattice | `LevelSet` over a Go signed-distance function; slow at fine detail, so it shows cancellation |

When a slider moves, the page aborts the request still in flight. The server
notices through the request's context and cancels that build inside Manifold
(`StatusContext` for lazy trees, `NewExecutionContextFrom` for `LevelSet`), so
stale work stops in milliseconds instead of running to completion. A semaphore
caps concurrent builds at `GOMAXPROCS`, and each build has a time limit.

## Repository layout

| Path | What |
|---|---|
| `*.go` | The `manifold` package |
| `csrc/` | Bundled upstream sources: Manifold v3.5.5 (with its C API) and Clipper2, their licences, and `VERSIONS` |
| `cxx_*.cpp` | Generated unity files that make cgo compile `csrc/`: `cxx_clipper2.cpp`, `cxx_manifold.cpp`, `cxx_manifold_smoothing.cpp`, `cxx_manifoldc.cpp` |
| `cmd/manifold-demo/` | The demo app |
| `scripts/vendor-manifold.sh` | Regenerates `csrc/` and the `cxx_*.cpp` files from pinned upstream commits |
| `scripts/build-manifold.sh` | Builds Manifold with CMake, only for `-tags manifold_system` development |
| `compare/puregocheck/` | Separate module: robustness comparison against pure-Go CSG libraries |

## Build options

- **Default:** compile the bundled sources. Nothing to install beyond the
  compiler.
- **`-tags manifold_system`:** skip the bundled sources and link a Manifold C
  API you built yourself (static or shared `manifoldc`, `manifold`,
  `Clipper2`):

  ```sh
  CGO_CFLAGS=-I$PREFIX/include CGO_LDFLAGS=-L$PREFIX/lib go build -tags manifold_system ./...
  ```

- **Updating Manifold:** bump the versions at the top of
  `scripts/vendor-manifold.sh` and rerun it. `TestCAPICoverage` then fails
  until every new C function is bound or explicitly listed.

## Licence

Third-party code in `csrc/` keeps its own licence: Manifold is Apache-2.0
(`csrc/manifold/LICENSE`) and Clipper2 is the Boost Software License 1.0
(`csrc/clipper2/LICENSE`).

## Design notes

### Bundling the C++ instead of prebuilt libraries
cgo compiles any `.c`/`.cpp` file in a package directory, so shipping the
sources makes `go get` self-contained (the approach of `mattn/go-sqlite3`).
The alternatives were worse: prebuilt archives mean binary blobs per OS and
architecture that users must trust, and "install Manifold first" loses most
users at step one. Details:

- **One unity file per library.** cgo only compiles files at the package
  root, so each generated `cxx_*.cpp` `#include`s the `csrc/` sources of one
  library, in order. Upstream reuses names inside anonymous namespaces across
  files, and `smoothing.cpp` clashes with `boolean_result.cpp` (both define an
  anonymous `Barycentric`), so `smoothing.cpp` has a unity file of its own.
- **Settings cgo will not take as flags.** cgo's flag allowlist rejects
  `-ffp-contract=off` and `-D` values containing `-` (`MANIFOLD_PAR=-1`), so
  `csrc/config.h`, included first by every generated file, sets them with a pragma and
  `#define`s. Upstream disables FMA contraction because fused multiply-adds
  change floating-point results; I checked that the pragma removes FMA
  instructions with `-mfma`.
- **`-g0`.** cgo compiles C++ with `-g` by default, which added ~30 MB of
  debug info to every binary (the demo went from 51 MB to 19 MB).
- **Reproducible.** `vendor-manifold.sh` clones the pinned Manifold tag and the
  Clipper2 commit that release pins, applies upstream's own Clipper2 patch, and
  refuses to run if the two pins disagree. The vendored tree is byte-identical
  to what upstream's CMake build compiles.
- **Verified like a stranger would use it.** A test harness packs the module
  exactly as the module proxy serves it (only git-visible files), serves it
  from a file `GOPROXY`, and builds a program against it with empty module and
  build caches.

### Pinned to Manifold v3.5.5 (not master)
Master is 4.0.0-alpha and its C API differs: constructors return owned
pointers, while v3.5.x constructs into caller-allocated memory
(`manifold_alloc_manifold()` + a `void* mem` argument). I pinned the latest
release for stability.

### Why Clipper2 is included even for 3D-only use
The C API requires Manifold's 2D `CrossSection` support, whose default backend
is Clipper2. The alternative backend (`boolean2`) is marked experimental.

### Booleans are lazy, and `manifold_status` forces evaluation
Measured: eight chained unions of 256-segment spheres return in ~0.8 ms total;
the first `manifold_status` call on the result takes ~460 ms, and `volume`
afterwards takes ~1.5 ms. Manifold builds an internal CSG tree and evaluates it
on demand, so the binding routes every query through `Status` first and
reports evaluation errors there.

### Ownership: `Close` plus `runtime.AddCleanup`, not `SetFinalizer`
Every function returning a handle returns a new one the caller owns. `Close`
frees it immediately; a cleanup registered with `runtime.AddCleanup` frees it
if it becomes unreachable unclosed. Details that matter:

- **AddCleanup over SetFinalizer.** Since Go 1.24 `AddCleanup` is the
  recommended replacement: it can't resurrect the object, doesn't delay
  collection by a GC cycle, and returns a handle that `Close` cancels with
  `Stop()`.
- **The cleanup captures only the C pointer**, never the wrapper. Capturing
  the wrapper would keep it reachable and the cleanup would never run.
- **Free exactly once.** `Close` stops the cleanup *before* freeing, then nils
  the pointer, so `Close` is idempotent and the GC can't double-free.
- **`runtime.KeepAlive` after each cgo call.** Without it the wrapper can become
  unreachable while C is still using its pointer, letting the cleanup free
  memory mid-call.
- **Operands can be closed early.** Manifold's C++ objects share geometry by
  reference count, so closing `a` and `b` before evaluating `a.Union(b)` is
  safe (tested).

Tests check this with a package-internal live-handle counter: `Close` frees
exactly once, closed handles aren't freed again by the GC, and unclosed handles
are freed by the cleanup. The counter is strict enough to catch a test that
forgets to close a handle: the run fails when the GC frees it during a later
test. A C-heap leak check (ASan/Valgrind) on Linux is still to do.

### Concurrency
Distinct handles can be used from different goroutines, including handles that
share a subtree: Manifold guards lazy evaluation with a mutex (`csg_tree.cpp`,
`manifold.cpp`). Tests run 8 goroutines against one shared operand, and 8
goroutines racing to force the *same* unevaluated Boolean, comparing every
result with a sequential run, under `-race`.

### Cancellation
Go can't interrupt a running cgo call, but Manifold can cancel itself:
`ExecutionContext` is checked between sub-Booleans, and inside `LevelSet`,
`Hull`, Minkowski and mesh import. `NewExecutionContextFrom(ctx)` wires one to
a `context.Context` with `context.AfterFunc`, and `StatusContext` is built on
it.

The subtle part is that `AfterFunc` runs `Cancel` on its own goroutine, and
`stop()` cannot wait for a call that has already started, so a late `Cancel`
could touch the C++ object after `Close` freed it. `ExecutionContext` therefore
serialises `Cancel`, `Cancelled` and `Progress` with `Close` under a mutex;
after `Close` they return `ErrClosed`. A stress test races them under `-race`,
and fails with a data race if the lock is removed from `Cancel` (checked).

**Cancellation poisons the tree** (measured, and documented upstream).
Manifold records `Cancelled` in the shared CSG nodes, so the original handle
and every handle sharing them report `Cancelled` from then on. Never cache a
cancelled result; rebuild from inputs to retry.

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

### STL is pure Go
manifoldc has no STL support. `WriteSTL` writes binary STL with facet normals
computed from each triangle's winding; `ReadSTL` reads binary or ASCII
(recognising binary by its exact size, since some binary files also start with
`solid`) and shares exactly coincident vertices, so files from CAD tools come
back as connected meshes that `OfMeshGL` accepts.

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
  them at start-up only. Their defaults are coarse for small radii (a
  0.3-radius circle gets 4 segments), so pass explicit segment counts where
  roundness matters.

### Upstream behaviour found while testing (reproduced in plain C)
- `SmoothOut` on a tetrahedron where every edge stays sharp, then `Refine`,
  gives volume 0, and `RefineToTolerance` on it never returns. A small C
  program against the same library gives the same result, so this is
  Manifold v3.5.5's behaviour, not the binding's. Smoothing a sphere works.
- `HullPoints` with coplanar or too few points returns a flat zero-volume
  result rather than an error or an empty manifold.
- `ReadOBJ` of empty input returns an empty manifold, not an error.
- An explicit `Revolve` segment count divides the given angle, not a full
  turn.
- `Genus` is `1 - surfaces + handles` over the whole mesh, so a solid with
  internal voids (each a separate surface) reports a negative genus. The demo
  separates the two with `Decompose`.

### Coverage and testing
`TestCAPICoverage` parses `manifoldc.h` and fails if any function is neither
called from the binding nor listed, with a reason, as covered another way. The
listed ones are memory plumbing (`*_size`, `destruct_*`), C-vector helpers
replaced by slices, mesh constructors subsumed by `*_w_options`, and `MeshGL`
accessors ported to Go. The count is 244 called and 50 covered another way.

Statement coverage is 96.5% for the package. The suite passes under `-race`,
`cgocheck2`, 10 repeated runs, and with `-tags manifold_system` against a
CMake-built library. `go vet` enforces the `go 1.24` floor on standard-library
APIs.

### Benchmarks
Ryzen 5 3600, Windows/MinGW, bundled build, three runs each; orders of magnitude only:

| Benchmark | Time/op |
|---|---|
| Bare cgo call (`manifold_get_circular_segments`) | ~48 ns |
| `Volume` on an evaluated cube (2 cgo calls + Manifold's locks) | ~285 ns |
| `Cube` + `Close` | ~7 µs |
| `MeshGL` copy, 8192-triangle sphere (all 10 arrays) | ~77 µs |
