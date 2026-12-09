# Pure-Go CSG smoke test

Run: 2026-12-08, Go 1.27.4 windows/amd64, `GOWORK=off CGO_ENABLED=0 go build -o puregocheck.exe . && ./puregocheck.exe`
(`GOWORK=off` is needed because `go-manifold/go.work` does not list this module.)

## Libraries

| Library | Import path | Version used | License | Notes |
|---|---|---|---|---|
| reactivego/csg | `github.com/reactivego/csg` | **not importable** | MIT | Every tag (v0.0.1 to v0.0.4) has a go.mod declaring `module github.com/vibrantgio/csg`, so `go get github.com/reactivego/csg@v0.0.4` fails with "module declares its path as: github.com/vibrantgio/csg". v0.0.4 has the same commit hash (2055ee5b) as vibrantgio v0.0.4, and v0.0.2 to v0.0.4 Go sources match vibrantgio v0.0.4 byte for byte. It is the same code, so the vibrantgio rows cover it. |
| vibrantgio/csg | `github.com/vibrantgio/csg` | v0.0.4 (commit 2055ee5b6577) | MIT | csg.js BSP port, float64, PlaneEPSILON 1e-5 |
| nsgo-dev/game csg | `github.com/nsgo-dev/game/pkg/world3d/csg` | v0.4.0-rc.3 (commit 8d17d1d1f1cf) | Apache-2.0 | Marked "experimental" in doc.go. Not present in v0.3.0, the latest stable tag. BSP with float64 internals, float32 mesh I/O (`FromMesh`/`ToMesh`), T-junction healing in `ToMesh`, and a hard op budget (`maxPolygonBudget = 250000`) that returns `ErrComplexityLimit`. The module pulls in many deps (pgx, quic-go, sqlite, and others) but builds with CGO_ENABLED=0. |
| celer/csg | `github.com/celer/csg/csg` | v0.0.0-20191030161534-d8cc64d610e3 | MIT | csg.js port with octree splitter. No go.mod. |

## Results

Each case runs in a child process with a 10 s timeout. Wall ms is the mean per-op time over repeated runs (at least 200 ms total or 1000 runs). It includes conversion to and from the library's types but not the mesh check. Bad edges are counted after welding vertices at 1e-6: an edge is bad unless exactly two triangles share it with opposite orientation. Comps counts edge-connected components after welding.

| Library | Fixture | Status | Tris | Volume | Expected | Abs err | Bad edges | Degen | Comps | Wall ms |
|---|---|---|---|---|---|---|---|---|---|---|
| vibrantgio/csg | a_overlap_union | ok | 24 | 1.500000 | 1.500000 | 0.00e+00 | 12 | 0 | 2 | 0.04 |
| vibrantgio/csg | b_coplanar_subtract | ok | 16 | 0.500000 | 0.500000 | 0.00e+00 | 12 | 0 | 2 | 0.03 |
| vibrantgio/csg | c_face_touch_union | ok | 20 | 2.000000 | 2.000000 | 2.22e-16 | 0 | 0 | 1 | 0.03 |
| vibrantgio/csg | d_edge_touch_union | ok | 24 | 2.000000 | 2.000000 | 0.00e+00 | 1 (0 off contact edge) | 0 | 1 | 0.03 |
| vibrantgio/csg | e1_identical_union | ok | 12 | 1.000000 | 1.000000 | 1.11e-16 | 0 | 0 | 1 | 0.03 |
| vibrantgio/csg | e2_identical_subtract | ok | 0 | 0.000000 | 0.000000 | 0.00e+00 | 0 | 0 | 0 | 0.02 |
| vibrantgio/csg | f_cyl_minus_cube | ok | 102 | 0.585271 | 0.585271 | 2.22e-16 | 6 | 0 | 1 | 0.24 |
| vibrantgio/csg | g_sphere_minus_rot | ok | 0 | 0.000000 | 0.000000 | 0.00e+00 | 0 | 0 | 0 | 71.75 |
| vibrantgio/csg | s1_sphere_minus_self | ok | 0 | 0.000000 | 0.000000 | 0.00e+00 | 0 | 0 | 0 | 71.13 |
| vibrantgio/csg | s2_small_sphere_minus_rot | ok | 0 | 0.000000 | 0.000000 | 0.00e+00 | 0 | 0 | 0 | 1.49 |
| vibrantgio/csg | s3_sphere_minus_shifted | ok | 5600 | 1.855925 | NaN | n/a | 1008 | 0 | 6 | 123.37 |
| nsgo-dev/game csg | a_overlap_union | ok | 28 | 1.500000 | 1.500000 | 4.44e-16 | 0 | 0 | 1 | 0.13 |
| nsgo-dev/game csg | b_coplanar_subtract | ok | 20 | 0.500000 | 0.500000 | 0.00e+00 | 0 | 0 | 1 | 0.10 |
| nsgo-dev/game csg | c_face_touch_union | ok | 20 | 2.000000 | 2.000000 | 2.22e-16 | 0 | 0 | 1 | 0.10 |
| nsgo-dev/game csg | d_edge_touch_union | ok | 24 | 2.000000 | 2.000000 | 4.44e-16 | 1 (0 off contact edge) | 0 | 1 | 0.12 |
| nsgo-dev/game csg | e1_identical_union | ok | 12 | 1.000000 | 1.000000 | 1.11e-16 | 0 | 0 | 1 | 0.07 |
| nsgo-dev/game csg | e2_identical_subtract | ok | 0 | 0.000000 | 0.000000 | 0.00e+00 | 0 | 0 | 0 | 0.03 |
| nsgo-dev/game csg | f_cyl_minus_cube | ok | 104 | 0.585271 | 0.585271 | 2.15e-08 | 0 | 0 | 1 | 0.46 |
| nsgo-dev/game csg | g_sphere_minus_rot | error (csg: complexity limit exceeded) | 0 | 0.000000 | 0.000000 | 0.00e+00 | 0 | 0 | 0 | 7.68 |
| nsgo-dev/game csg | s1_sphere_minus_self | error (csg: complexity limit exceeded) | 0 | 0.000000 | 0.000000 | 0.00e+00 | 0 | 0 | 0 | 7.69 |
| nsgo-dev/game csg | s2_small_sphere_minus_rot | ok | 0 | 0.000000 | 0.000000 | 0.00e+00 | 0 | 0 | 0 | 1.49 |
| nsgo-dev/game csg | s3_sphere_minus_shifted | error (csg: complexity limit exceeded) | 0 | 0.000000 | NaN | n/a | 0 | 0 | 0 | 7.69 |
| celer/csg | a_overlap_union | ok | 24 | 1.500000 | 1.500000 | 0.00e+00 | 12 | 0 | 2 | 0.04 |
| celer/csg | b_coplanar_subtract | ok | 16 | 0.500000 | 0.500000 | 0.00e+00 | 12 | 0 | 2 | 0.03 |
| celer/csg | c_face_touch_union | ok | 20 | 2.000000 | 2.000000 | 2.22e-16 | 0 | 0 | 1 | 0.03 |
| celer/csg | d_edge_touch_union | ok | 24 | 2.000000 | 2.000000 | 0.00e+00 | 1 (0 off contact edge) | 0 | 1 | 0.03 |
| celer/csg | e1_identical_union | ok | 12 | 1.000000 | 1.000000 | 1.11e-16 | 0 | 0 | 1 | 0.03 |
| celer/csg | e2_identical_subtract | ok | 0 | 0.000000 | 0.000000 | 0.00e+00 | 0 | 0 | 0 | 0.02 |
| celer/csg | f_cyl_minus_cube | ok | 102 | 0.585271 | 0.585271 | 2.22e-16 | 6 | 0 | 1 | 0.19 |
| celer/csg | g_sphere_minus_rot | ok | 0 | 0.000000 | 0.000000 | 0.00e+00 | 0 | 0 | 0 | 77.55 |
| celer/csg | s1_sphere_minus_self | ok | 0 | 0.000000 | 0.000000 | 0.00e+00 | 0 | 0 | 0 | 78.91 |
| celer/csg | s2_small_sphere_minus_rot | ok | 0 | 0.000000 | 0.000000 | 0.00e+00 | 0 | 0 | 0 | 1.51 |
| celer/csg | s3_sphere_minus_shifted | ok | 5600 | 1.855925 | NaN | n/a | 1008 | 0 | 6 | 104.75 |

No case panicked or hung. The only non-ok status is nsgo's `ErrComplexityLimit`, which it returns cleanly as an error.

## Observations

- **Volume** was correct (to within 2e-8) on every fixture a to g for every library that returned a result.
- **Watertightness (vibrantgio, celer)**: a, b and f leave T-junctions (12, 12 and 6 bad edges). In a and b the two pieces do not even share a welded edge (2 components). These are the classic csg.js BSP artifacts. c, e1 and e2 come out closed.
- **Watertightness (nsgo)**: closed on a, b, c, e1, e2 and f, which is consistent with its T-junction healing pass.
- **d (edge touch)**: all three libraries return 24 triangles, volume 2.0, and exactly 1 bad edge: the shared edge x=1,y=1, used by 4 triangles. No bad edges exist off that line. The output is two closed boxes that share an edge, so it is not a 2-manifold mesh. No library reports it as two separate solids because none has that concept.
- **g (sphere minus itself rotated 1e-7 rad)**: vibrantgio and celer return empty (volume 0, which is plausible). nsgo returns `ErrComplexityLimit` after about 8 ms. Supplementary rows s1 to s3 show the limit is about size, not the near-degeneracy. nsgo also fails on the same 960-triangle sphere minus itself (s1) and minus a plainly shifted copy (s3). It succeeds on a 120-triangle sphere (s2).
- **s3 (non-degenerate sphere minus shifted sphere)**: vibrantgio and celer return 5600 triangles, 1008 bad edges and 6 components. The volume agrees between the two (1.855925) but was not checked against an analytic value.

## Caveats

- All libraries get the same input meshes, built in `fixtures.go` as indexed triangles. No library primitives are used, so tessellation is identical. The csg.js ports receive triangles, not quads or n-gon caps, which can change split counts compared with their native primitives.
- Cylinder: 32 segments with vertices at 2πk/32, so vertices lie on the axes. Fan caps use a centre vertex. Expected volume = 0.75 · (32/2)·0.5²·sin(2π/32) = 0.5852710 (exact for the polygonal cylinder). The cube's z faces are coplanar with the cylinder caps.
- Sphere: UV sphere with 32 segments × 16 rings (960 triangles). The copy is rotated by 1e-7 rad about (1,2,3) in float64. nsgo receives float32 positions, so for nsgo the 1e-7 rotation is partly quantised (float32 ulp near 1 is about 6e-8). This does not matter here, because nsgo fails the unrotated case too.
- Expected for g is about 0, not exactly 0 (the true result is a sliver of about 1e-7 volume). Empty output counts as correct.
- Wall times are from one Windows machine. Treat them as orders of magnitude, not benchmarks.
- reactivego/csg could not be imported under its own path (see above). It was not tested separately because its Go code is identical to vibrantgio.
- s1 to s3 are supplementary diagnostics added beyond the requested fixtures.
- Raw per-case data: `results.json`. Stderr log: `run.log`.
