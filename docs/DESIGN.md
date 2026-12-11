# Design notes

These notes cover the decisions that aren't obvious from the code.

## Bundling the C++

cgo compiles any `.c` or `.cpp` file in a package directory, so shipping the
Manifold sources keeps `go get` self-contained. The same approach is used by
`mattn/go-sqlite3`. Prebuilt archives would mean a binary per OS and
architecture, and "install Manifold first" loses most users at the first step.

cgo only builds files at the package root, so each generated `cxx_*.cpp` is a
unity file that includes the `csrc/` sources of one library in order. Upstream
reuses names inside anonymous namespaces, and `smoothing.cpp` clashes with
`boolean_result.cpp` (both define an anonymous `Barycentric`), so smoothing
gets a unity file of its own.

cgo's flag allowlist rejects `-ffp-contract=off` and `-D` values containing a
dash (`MANIFOLD_PAR=-1`). `csrc/config.h` is included first by every generated
file and sets them with a pragma and `#define`s instead. Upstream turns off FMA
contraction because fused multiply-adds change floating-point results. The
files are built with `-g0`, because cgo's default `-g` added about 30 MB of
debug info to each binary (the demo went from 51 MB to 19 MB).

The binding is pinned to Manifold v3.5.5, not master, whose C API differs.
Clipper2 is included even for 3D-only use, because the C API needs
`CrossSection`, which defaults to Clipper2. `scripts/vendor-manifold.sh` refuses
to run if the Manifold and Clipper2 pins disagree.

## Laziness

Booleans and transforms build a CSG tree that Manifold evaluates on first use.
In one measurement, eight chained unions of 256-segment spheres returned in
about 0.8 ms. The first `manifold_status` on the result then took about 460 ms.
The binding sends every query through `Status` first, so evaluation errors come
back from the call that triggered them.

## Ownership: `Close` and `AddCleanup`

Every function that returns a handle returns a new one the caller owns. `Close`
frees it at once. A cleanup registered with `runtime.AddCleanup` frees it if it
becomes unreachable while still open.

- `AddCleanup` is used instead of `SetFinalizer`. It can't resurrect the
  object, it doesn't delay collection by a GC cycle, and `Close` cancels it
  with `Stop()`.
- The cleanup captures only the C pointer. Capturing the wrapper would keep it
  reachable, and the cleanup would never run.
- `Close` stops the cleanup before freeing, then nils the pointer, so it is
  idempotent and the GC can't free twice.
- Each cgo call is followed by `runtime.KeepAlive`. Otherwise the wrapper can
  become unreachable while C still uses the pointer.

Manifold's C++ objects share geometry by reference count, so closing operands
early is safe. A package-internal live-handle counter checks the rest: each
handle is freed exactly once, and a test that forgets to close a handle fails
when the GC frees it during a later test. CI also runs a C-heap leak check under
ASan on Linux.

## Cancellation and concurrency

Go can't interrupt a running cgo call, but Manifold can cancel itself. An
`ExecutionContext` is checked between sub-Booleans and inside `LevelSet`,
`Hull`, Minkowski sums and mesh import. `NewExecutionContextFrom(ctx)` connects
one to a `context.Context` with `context.AfterFunc`.

`AfterFunc` runs `Cancel` on its own goroutine, and `stop()` can't wait for a
call that has already started. A late `Cancel` could therefore touch a freed
object. `ExecutionContext` serialises `Cancel`, `Cancelled` and `Progress` with
`Close` under a mutex, and a stress test under `-race` covers the race. Without
the lock, that test fails with a data race.

Cancellation poisons the tree. Manifold records `Cancelled` in the shared CSG
nodes, so every handle sharing them reports `Cancelled` from then on. Rebuild
from the inputs rather than retrying a cancelled result.

Manifold guards lazy evaluation with a mutex, so distinct handles can be used
from different goroutines, even when they share a subtree.

## Go callbacks through C

`Warp`, `SetProperties`, `LevelSet`, `CrossSection.Warp` and the OBJ writers
take Go functions. Go pointers can't pass through C's `void*` context, so the
binding passes a `runtime/cgo.Handle`, an integer ID. The shims in
`callback_shims.go` convert it back and call the `//export`ed Go functions.
cgo doesn't allow C definitions in a file that uses `//export`, which is why
the shims live in their own file.

Panics must not unwind through C++. Each exported function records the first
panic and turns later calls into no-ops. The operation then returns a
`*PanicError` and frees its result. Callbacks run eagerly, so their handles
are deleted when the call returns; a stored handle would be a use-after-free.
The slices `SetProperties` passes to its callback alias C++ memory and are valid
only during the call.

## Pinning Go memory and validating input

manifoldc reads mesh arrays through raw pointers with lengths the caller
supplies, so a short slice would be an out-of-bounds read. `OfMeshGL`, `Merge`
and `Smooth` check every length in Go first and return `ErrInvalidArgument`.
Index ranges and topology are left to Manifold, which checks them before use.

The mesh options struct holds pointers, and Go memory passed to C may only point
to pinned memory. Those slices are pinned with `runtime.Pinner` for the call.
The suite passes under `GOEXPERIMENT=cgocheck2`, which checks every pointer
passed to C at run time.

## What the C API can't do

`OfMeshGL` drops `FaceID`, `RunTransform`, `RunFlags` and `Tolerance`, because
the mesh constructors have no parameters for them, so they are output-only in
the binding. Polygons have no bulk accessor, so reading one back costs a cgo
call per point. The circular-resolution settings are unsynchronised globals,
so set them once at start-up. Their defaults are coarse for small radii (a
0.3-radius circle gets 4 segments), so pass explicit segment counts where
roundness matters.

## Upstream behaviour found while testing

The first case below reproduces in a small C program against the same library,
so it belongs to Manifold v3.5.5 and not to the binding. `SmoothOut` on a
tetrahedron where every edge stays sharp, followed by `Refine`, gives volume 0,
and `RefineToTolerance` on that result never returns. Smoothing a sphere works.

`HullPoints` with coplanar or too few points returns a flat zero-volume result,
not an error. `ReadOBJ` of empty input returns an empty manifold. An explicit
`Revolve` segment count divides the given angle, not a full turn. `Genus` is
`1 - surfaces + handles` over the whole mesh, so a solid with internal voids
reports a negative genus.
