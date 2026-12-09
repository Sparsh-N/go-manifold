# go-manifold

Go bindings for [Manifold](https://github.com/elalish/manifold) (via its C API,
`manifoldc`) and a CSG-as-a-service HTTP API built on them.

> Status: days 3–4 done. The binding covers primitives, transforms, Booleans,
> mesh extraction, volume and bounding box, with explicit `Close` plus a GC
> cleanup. Next: the sequential HTTP service.

## Binding API

```go
a, err := manifold.Cube(1, 1, 1, false)   // also Sphere, Cylinder
defer a.Close()
b, err := a.Translate(0.5, 0, 0)          // also Rotate (degrees), Scale
defer b.Close()
u, err := a.Union(b)                      // also Difference, Intersection
defer u.Close()
v, err := u.Volume()                      // forces evaluation; also Status, IsEmpty, BoundingBox
mesh, err := u.Mesh()                     // flat []float32 positions + []uint32 triangle indices
```

Errors are values: `ErrClosed` for a closed or nil handle, and `manifold.Error`
for Manifold's status codes (`errors.Is(err, manifold.InvalidConstruction)`).
Nothing panics.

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

- **Cancellation:** checking `ctx` "between nodes" only helps if each node is
  forced. Otherwise every node returns instantly and all the work happens at
  mesh extraction, which cannot be interrupted.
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

### cgo
- cgo calls can't be cancelled mid-call. See above for where `ctx` is checked.
- Test files can't use cgo directly, so tests call Go wrappers.
- Mesh extraction makes one cgo call per array: manifoldc `memcpy`s straight
  into a Go-allocated slice, which is legal because the buffer holds no Go
  pointers and C doesn't keep it.

Benchmarks (Ryzen 5 3600, Windows/MinGW, one run, so orders of magnitude only):

| Benchmark | Time/op |
|---|---|
| Bare cgo call (`manifold_get_circular_segments`) | ~48 ns |
| `Volume` on an evaluated cube (2 cgo calls + Manifold's locks) | ~284 ns |
| `Cube` + `Close` | ~7 µs |
| `Mesh` copy, 8192-triangle sphere | ~63 µs |
