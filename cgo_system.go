//go:build manifold_system

package manifold

// With -tags manifold_system the bundled sources are skipped and the package
// links a Manifold C API you installed yourself (manifoldc, manifold and
// Clipper2, matching the version in csrc/VERSIONS). Point cgo at it with
// CGO_CFLAGS=-I<prefix>/include and CGO_LDFLAGS=-L<prefix>/lib.

/*
#cgo LDFLAGS: -lmanifoldc -lmanifold -lClipper2
#cgo linux LDFLAGS: -lstdc++ -lm
#cgo darwin LDFLAGS: -lc++
#cgo windows LDFLAGS: -Wl,-Bstatic -lstdc++ -lwinpthread -Wl,-Bdynamic
*/
import "C"
