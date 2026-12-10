package manifold

// C shims that pass the exported Go callbacks (callbacks.go) to manifoldc.
// The handle arrives as uintptr_t and is converted to void* in C, which keeps
// the integer-to-pointer conversion out of Go (where vet rightly flags it).

/*
#include <stdint.h>
#include <manifold/manifoldc.h>

extern ManifoldVec3 goManifoldWarp3(double, double, double, void*);
extern ManifoldVec2 goCrossSectionWarp(double, double, void*);
extern double goManifoldSdf(double, double, double, void*);
extern void goManifoldSetProps(double*, ManifoldVec3, double*, void*);
extern void goManifoldWriteOBJ(char*, void*);

// manifoldc declares old_prop as const double*; cgo cannot express const, so
// the exported Go function takes double* and is cast here.
typedef void (*set_props_fn)(double*, ManifoldVec3, const double*, void*);

static ManifoldManifold* shim_warp(void* mem, ManifoldManifold* m, uintptr_t h) {
	return manifold_warp(mem, m, goManifoldWarp3, (void*)h);
}

static ManifoldCrossSection* shim_cross_section_warp(void* mem, ManifoldCrossSection* cs, uintptr_t h) {
	return manifold_cross_section_warp_context(mem, cs, goCrossSectionWarp, (void*)h);
}

static ManifoldManifold* shim_set_properties(void* mem, ManifoldManifold* m, int num_prop, uintptr_t h) {
	return manifold_set_properties(mem, m, num_prop, (set_props_fn)goManifoldSetProps, (void*)h);
}

static ManifoldManifold* shim_level_set(void* mem, ManifoldBox* bounds, double edge_length,
                                        double level, double tolerance, int seq, uintptr_t h) {
	if (seq) {
		return manifold_level_set_seq(mem, goManifoldSdf, bounds, edge_length, level, tolerance, (void*)h);
	}
	return manifold_level_set(mem, goManifoldSdf, bounds, edge_length, level, tolerance, (void*)h);
}

static ManifoldManifold* shim_ec_level_set(void* mem, ManifoldExecutionContext* ec, ManifoldBox* bounds,
                                           double edge_length, double level, double tolerance, int seq,
                                           uintptr_t h) {
	if (seq) {
		return manifold_execution_context_level_set_seq(mem, ec, goManifoldSdf, bounds, edge_length,
		                                                level, tolerance, (void*)h);
	}
	return manifold_execution_context_level_set(mem, ec, goManifoldSdf, bounds, edge_length, level,
	                                            tolerance, (void*)h);
}

static void shim_write_obj(ManifoldManifold* m, uintptr_t h) {
	manifold_write_obj(m, goManifoldWriteOBJ, (void*)h);
}

static void shim_meshgl64_write_obj(ManifoldMeshGL64* m, uintptr_t h) {
	manifold_meshgl64_write_obj(m, goManifoldWriteOBJ, (void*)h);
}
*/
import "C"

import "unsafe"

// Static C functions are only visible to cgo in the file whose preamble
// defines them, so the rest of the package calls these Go wrappers.

func cWarp(mem unsafe.Pointer, m *C.ManifoldManifold, h C.uintptr_t) *C.ManifoldManifold {
	return C.shim_warp(mem, m, h)
}

func cCrossSectionWarp(mem unsafe.Pointer, cs *C.ManifoldCrossSection, h C.uintptr_t) *C.ManifoldCrossSection {
	return C.shim_cross_section_warp(mem, cs, h)
}

func cSetProperties(mem unsafe.Pointer, m *C.ManifoldManifold, numProp int, h C.uintptr_t) *C.ManifoldManifold {
	return C.shim_set_properties(mem, m, C.int(numProp), h)
}

func cLevelSet(mem unsafe.Pointer, ec *C.ManifoldExecutionContext, bounds *C.ManifoldBox,
	edgeLength, level, tolerance float64, seq bool, h C.uintptr_t) *C.ManifoldManifold {
	if ec != nil {
		return C.shim_ec_level_set(mem, ec, bounds, C.double(edgeLength), C.double(level), C.double(tolerance), cbool(seq), h)
	}
	return C.shim_level_set(mem, bounds, C.double(edgeLength), C.double(level), C.double(tolerance), cbool(seq), h)
}

func cWriteOBJ(m *C.ManifoldManifold, h C.uintptr_t) { C.shim_write_obj(m, h) }

func cMeshGL64WriteOBJ(m *C.ManifoldMeshGL64, h C.uintptr_t) { C.shim_meshgl64_write_obj(m, h) }
