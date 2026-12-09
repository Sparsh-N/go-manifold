// Package manifold is a Go binding over Manifold's C API (manifoldc).
//
// Build Manifold first: scripts/build-manifold.sh installs static libraries
// into third_party/install, which the flags below point at.
package manifold

/*
#cgo CFLAGS: -I${SRCDIR}/../third_party/install/include
#cgo LDFLAGS: -L${SRCDIR}/../third_party/install/lib -lmanifoldc -lmanifold -lClipper2
#cgo linux LDFLAGS: -lstdc++ -lm
#cgo windows LDFLAGS: -Wl,-Bstatic -lstdc++ -lwinpthread -Wl,-Bdynamic
#include <manifold/manifoldc.h>
*/
import "C"
