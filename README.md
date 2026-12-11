# go-manifold

Go bindings for [Manifold](https://github.com/elalish/manifold), a library for
constructive solid geometry (CSG) on triangle meshes. Booleans give watertight
output from watertight input, including on coplanar faces and touching edges,
which is where simpler CSG libraries tend to break.

The package wraps Manifold's whole C API (v3.5.5). The C++ source is bundled,
so `go get` is all you need.

![The demo app showing a twisted vase](docs/demo.png)

## Install

```sh
go get github.com/Sparsh-N/go-manifold
```

You need Go 1.24 or later, cgo (`CGO_ENABLED=1`) and a C++17 compiler:

| OS | Compiler |
|---|---|
| Linux | gcc/g++ or clang (`apt install build-essential`) |
| macOS | Xcode command-line tools (`xcode-select --install`) |
| Windows | MinGW-w64 gcc, from [MSYS2](https://www.msys2.org/) (`pacman -S mingw-w64-ucrt-x86_64-gcc`) or [winlibs](https://winlibs.com/). cgo can't use MSVC. |

The first build compiles about 15,000 lines of C++ and takes around 30 seconds.
Later builds use the Go build cache. Windows binaries link statically, so they
don't need MinGW DLLs at run time.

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

`go doc github.com/Sparsh-N/go-manifold` has the full reference, and
[`example_test.go`](example_test.go) has more examples.

## API overview

Solids are `Manifold` values and 2D regions are `CrossSection` values. Each
operation returns a new value and leaves its inputs alone. A few examples:

| Area | Examples |
|---|---|
| Solids | `Cube`, `Sphere`, `Extrude`, `LevelSet` |
| Booleans | `Union`, `Difference`, `BatchBoolean`, `MinkowskiSum` |
| Meshes and files | `MeshGL`, `WriteSTL`, `ReadOBJ` |

Call `Close` on values you are done with. Errors are returned, not panicked.
[docs/DESIGN.md](docs/DESIGN.md) covers ownership, laziness and cancellation.

## Demo app

[`cmd/manifold-demo`](cmd/manifold-demo) is a small web app with four
parametric models. The server rebuilds a model when a slider moves, and the
browser draws it with three.js.

```sh
go run ./cmd/manifold-demo
```

Then open http://localhost:8080. A slider move cancels the build still in
flight, and the cancellation reaches Manifold.

## Build options

To link a Manifold C API you built yourself, use the `manifold_system` tag
instead of the bundled sources:

```sh
CGO_CFLAGS=-I$PREFIX/include CGO_LDFLAGS=-L$PREFIX/lib go build -tags manifold_system ./...
```

To update Manifold, change the versions at the top of
`scripts/vendor-manifold.sh` and rerun it. `TestCAPICoverage` then fails until
every new C function is bound or listed as covered another way.

## Why not a pure-Go library?

A pure-Go library would avoid cgo. In a smoke test in
[`compare/puregocheck`](compare/puregocheck) (not run in CI), the pure-Go
libraries handled touching and coplanar inputs poorly:

| Library | Result on the fixtures |
|---|---|
| vibrantgio/csg, celer/csg | Volumes match, but open edges remain on the overlap, coplanar and cylinder cases |
| nsgo-dev/game csg | Closed output on most fixtures, but a complexity-limit error on the 960-triangle spheres |

Full numbers are in [`compare/puregocheck/RESULTS.md`](compare/puregocheck/RESULTS.md).

## Licence

Third-party code in `csrc/` keeps its own licence. Manifold is Apache-2.0
(`csrc/manifold/LICENSE`), and Clipper2 is the Boost Software License 1.0
(`csrc/clipper2/LICENSE`).
