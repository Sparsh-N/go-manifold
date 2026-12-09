package manifold

/*
#include <manifold/manifoldc.h>
*/
import "C"

// circularSegments returns how many segments Manifold uses by default for a
// circle of the given radius. It is pure arithmetic in C, which also makes it
// the baseline for measuring raw cgo call overhead (BenchmarkCgoBaseline).
func circularSegments(radius float64) int {
	return int(C.manifold_get_circular_segments(C.double(radius)))
}
