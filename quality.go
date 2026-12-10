package manifold

/*
#include <manifold/manifoldc.h>
*/
import "C"

// Circular resolution settings. These are process-wide globals inside
// Manifold, read whenever a circle, sphere or cylinder is built with
// segments = 0. Manifold does not synchronise them, so set them once at
// start-up, never while other goroutines are constructing shapes.

// CircularSegments returns how many segments Manifold uses by default for a
// circle of the given radius under the current settings. It is pure
// arithmetic in C, which also makes it the baseline for measuring raw cgo
// call overhead (BenchmarkCgoBaseline).
func CircularSegments(radius float64) int {
	return int(C.manifold_get_circular_segments(C.double(radius)))
}

// SetMinCircularAngle sets the largest angle, in degrees, a default circle
// segment may span. Default 10.
func SetMinCircularAngle(degrees float64) { C.manifold_set_min_circular_angle(C.double(degrees)) }

// SetMinCircularEdgeLength sets the shortest edge length a default circle
// segment may have. Default 1.
func SetMinCircularEdgeLength(length float64) {
	C.manifold_set_min_circular_edge_length(C.double(length))
}

// SetCircularSegments fixes the default segment count for every radius,
// overriding the angle and length limits. 0 restores them.
func SetCircularSegments(n int) { C.manifold_set_circular_segments(C.int(n)) }

// ResetToCircularDefaults restores all circular settings to their defaults.
func ResetToCircularDefaults() { C.manifold_reset_to_circular_defaults() }
