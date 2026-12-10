//go:build !manifold_system

package manifold

// The default build compiles the Manifold sources bundled in csrc/ through the
// cxx_*.cpp files, so the package needs only a C++17 compiler. The first build
// compiles about 15k lines of C++ (roughly 30s); afterwards the Go build cache
// reuses the objects.
//
// The C++ flags mirror upstream's Release build; the settings cgo does not
// allow as flags (-ffp-contract=off, MANIFOLD_PAR=-1) are in csrc/config.h,
// which every cxx_*.cpp file includes first. -g0 overrides cgo's default -g: debug info
// for the bundled C++ would otherwise add ~30 MB to every program using this
// package. Go links packages containing C++ with the
// C++ compiler driver, so the C++ standard library is linked automatically; on
// Windows everything is linked statically so binaries do not depend on MinGW
// runtime DLLs.

/*
#cgo CFLAGS: -I${SRCDIR}/csrc/manifold/bindings/c/include
#cgo CXXFLAGS: -std=c++17 -O3 -DNDEBUG -g0
#cgo CXXFLAGS: -I${SRCDIR}/csrc/manifold/include -I${SRCDIR}/csrc/manifold/bindings/c/include -I${SRCDIR}/csrc/clipper2/include
#cgo windows LDFLAGS: -static
*/
import "C"
