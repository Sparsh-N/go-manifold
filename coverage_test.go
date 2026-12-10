package manifold

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// notCalled lists the manifoldc functions the binding deliberately does not
// call, with the reason. Every other function in manifoldc.h must be called
// from a non-test .go file in this package; TestCAPICoverage enforces both
// directions, so the list cannot go stale.
var notCalled = map[string]string{
	// Memory plumbing for callers that manage their own storage. The binding
	// always uses manifold_alloc_* followed by manifold_delete_*.
	"manifold_box_size": "plumbing", "manifold_cross_section_size": "plumbing",
	"manifold_cross_section_vec_size": "plumbing", "manifold_execution_context_size": "plumbing",
	"manifold_manifold_pair_size": "plumbing", "manifold_manifold_size": "plumbing",
	"manifold_manifold_vec_size": "plumbing", "manifold_meshgl64_size": "plumbing",
	"manifold_meshgl_size": "plumbing", "manifold_polygons_size": "plumbing",
	"manifold_ray_hit_vec_size": "plumbing", "manifold_rect_size": "plumbing",
	"manifold_simple_polygon_size": "plumbing", "manifold_triangulation_size": "plumbing",
	"manifold_destruct_box": "plumbing", "manifold_destruct_cross_section": "plumbing",
	"manifold_destruct_cross_section_vec": "plumbing", "manifold_destruct_execution_context": "plumbing",
	"manifold_destruct_manifold": "plumbing", "manifold_destruct_manifold_vec": "plumbing",
	"manifold_destruct_meshgl": "plumbing", "manifold_destruct_meshgl64": "plumbing",
	"manifold_destruct_polygons": "plumbing", "manifold_destruct_ray_hit_vec": "plumbing",
	"manifold_destruct_rect": "plumbing", "manifold_destruct_simple_polygon": "plumbing",
	"manifold_destruct_triangulation": "plumbing",

	// C vectors are built with empty_vec + reserve + push_back; Go slices
	// replace indexed construction and assignment.
	"manifold_manifold_vec": "slices", "manifold_manifold_vec_set": "slices",
	"manifold_cross_section_vec": "slices", "manifold_cross_section_vec_set": "slices",

	// Subsumed by manifold_meshgl_w_options / manifold_meshgl64_w_options,
	// which take tangents and the other optional arrays too.
	"manifold_meshgl": "w_options", "manifold_meshgl_w_tangents": "w_options",
	"manifold_meshgl64": "w_options", "manifold_meshgl64_w_tangents": "w_options",

	// MeshGL is copied into a Go struct; copying it is a Go copy, and these
	// accessors are ported to Go with the same definitions as manifold::MeshGL.
	"manifold_meshgl_copy": "go value", "manifold_meshgl64_copy": "go value",
	"manifold_meshgl_num_vert": "go port", "manifold_meshgl_num_tri": "go port",
	"manifold_meshgl_num_run": "go port", "manifold_meshgl_backside": "go port",
	"manifold_meshgl_has_normals": "go port", "manifold_meshgl64_num_vert": "go port",
	"manifold_meshgl64_num_tri": "go port", "manifold_meshgl64_num_run": "go port",
	"manifold_meshgl64_backside": "go port", "manifold_meshgl64_has_normals": "go port",

	// Polygons are read with manifold_polygons_get_point; these are an
	// alternative route to the same points.
	"manifold_polygons_get_simple": "alt accessor", "manifold_simple_polygon_length": "alt accessor",
	"manifold_simple_polygon_get_point": "alt accessor",
}

func TestCAPICoverage(t *testing.T) {
	header, err := os.ReadFile(filepath.Join("csrc", "manifold", "bindings", "c", "include", "manifold", "manifoldc.h"))
	if err != nil {
		t.Skipf("manifoldc.h not found (run scripts/build-manifold.sh): %v", err)
	}
	decl := regexp.MustCompile(`\b(manifold_[a-z0-9_]+)\s*\(`)
	all := map[string]bool{}
	for _, m := range decl.FindAllStringSubmatch(string(header), -1) {
		all[m[1]] = true
	}

	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var src strings.Builder
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		// Skip comment lines (Go, and C inside cgo preambles) so a function
		// that is only mentioned in documentation does not count as called.
		for _, line := range strings.Split(string(b), "\n") {
			if !strings.HasPrefix(strings.TrimSpace(line), "//") {
				src.WriteString(line)
				src.WriteByte('\n')
			}
		}
	}
	called := map[string]bool{}
	for _, m := range regexp.MustCompile(`\b(manifold_[a-z0-9_]+)\b`).FindAllStringSubmatch(src.String(), -1) {
		called[m[1]] = true
	}

	var missing, stale []string
	for f := range all {
		if !called[f] && notCalled[f] == "" {
			missing = append(missing, f)
		}
		if called[f] && notCalled[f] != "" {
			stale = append(stale, f)
		}
	}
	for f := range notCalled {
		if !all[f] {
			stale = append(stale, f+" (not in header)")
		}
	}
	sort.Strings(missing)
	sort.Strings(stale)
	if len(missing) > 0 {
		t.Errorf("manifoldc functions neither called nor listed in notCalled:\n  %s", strings.Join(missing, "\n  "))
	}
	if len(stale) > 0 {
		t.Errorf("notCalled entries that are now called or no longer exist:\n  %s", strings.Join(stale, "\n  "))
	}
	t.Logf("%d functions in manifoldc.h: %d called, %d covered another way", len(all), len(all)-len(notCalled), len(notCalled))
}
