// Package manifold is a Go binding for Manifold
// (https://github.com/elalish/manifold), a fast and robust library for
// constructive solid geometry on triangle meshes. Its Booleans are guaranteed
// to produce manifold (watertight) output from manifold input, including on
// coplanar faces and touching edges.
//
// The package wraps Manifold's entire C API (manifoldc): 3D solids
// ([Manifold]), 2D regions ([CrossSection]), Booleans, hulls, Minkowski sums,
// extrusion and revolution, signed-distance level sets, smoothing and
// refinement, ray casts, mesh import and export (MeshGL, OBJ and STL), and
// cancellation through [context.Context].
//
// # Installing
//
// The Manifold C++ sources (and Clipper2, which it uses for 2D) are bundled,
// so go get is enough:
//
//	go get github.com/Sparsh-N/go-manifold
//
// The package uses cgo, so it needs CGO_ENABLED=1 and a C++17 compiler: gcc
// or clang on Linux, Xcode's clang on macOS, and MinGW-w64 gcc on Windows
// (cgo cannot use MSVC). The first build compiles the bundled C++, which
// takes about half a minute; the Go build cache makes later builds fast.
// To link a Manifold installation of your own instead, build with
// -tags manifold_system (see cgo_system.go).
//
// # Handles and ownership
//
// [Manifold], [CrossSection] and [ExecutionContext] are handles to C++
// objects. Every function that returns one returns a new handle the caller
// owns, and operations never modify their receiver:
//
//	a, _ := manifold.Cube(1, 1, 1, true)
//	b, _ := a.Translate(0.5, 0, 0) // a is unchanged
//
// Close frees a handle's C++ memory immediately. If a handle becomes
// unreachable without being closed, the garbage collector frees it, but the
// collector cannot see how much C++ memory a small handle holds, so
// long-running programs should Close handles they are done with. Closing a
// handle never invalidates handles derived from it: Manifold shares geometry
// between them by reference count.
//
// # Laziness and errors
//
// Booleans and transforms are lazy: they build a tree that Manifold evaluates
// on demand, so they are cheap and errors surface when a result is first
// used. Any query (Volume, MeshGL, ...) evaluates its receiver and returns an
// error if evaluation failed. Call [Manifold.Status] to evaluate explicitly,
// or [Manifold.StatusContext] to make the evaluation cancellable.
//
// Errors are values; nothing panics. [ErrClosed] reports use of a closed or
// nil handle, a [Error] value reports one of Manifold's status codes
// (errors.Is(err, manifold.NotManifold)), [ErrInvalidArgument] reports input
// rejected before it reached C, and [*PanicError] reports a panic inside a Go
// callback passed to Warp, SetProperties or LevelSet.
//
// # Concurrency
//
// Different handles may be used from different goroutines, even when they
// share geometry. A single handle may be queried concurrently, but must not
// be closed while another goroutine is using it. The circular-resolution
// settings ([SetCircularSegments] and friends) are global and unsynchronised
// in Manifold; set them once at start-up.
//
// # Coordinates and units
//
// Manifold is unitless. Angles are in degrees. Triangles wind
// counter-clockwise when viewed from outside the solid.
package manifold
