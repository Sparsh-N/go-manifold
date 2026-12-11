# Pure-Go CSG smoke test

Run on 2026-12-08 with Go 1.27.4 on windows/amd64: `CGO_ENABLED=0 go build -o puregocheck.exe . && ./puregocheck.exe`. The table goes to stdout.

## Libraries

| Library | Import path | Version used | License | Notes |
|---|---|---|---|---|
| reactivego/csg | `github.com/reactivego/csg` | **not importable** | MIT | Every tag declares `module github.com/vibrantgio/csg`, so it can't be fetched under its own path. The sources match vibrantgio v0.0.4, so it isn't tested separately. |
| vibrantgio/csg | `github.com/vibrantgio/csg` | v0.0.4 (commit 2055ee5b6577) | MIT | csg.js BSP port, float64, PlaneEPSILON 1e-5 |
| nsgo-dev/game csg | `github.com/nsgo-dev/game/pkg/world3d/csg` | v0.4.0-rc.3 (commit 8d17d1d1f1cf) | Apache-2.0 | Marked "experimental" in doc.go and absent from v0.3.0. BSP with float64 internals, float32 mesh I/O, T-junction healing in `ToMesh`, and an op budget that returns `ErrComplexityLimit`. Many dependencies, but it builds with CGO_ENABLED=0. |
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

No case panicked or hung. The only error is nsgo's `ErrComplexityLimit`.

## Observations

- Volume was correct to within 2e-8 on fixtures a to g for every library that returned a result.
- vibrantgio and celer leave T-junctions on a, b and f (12, 12 and 6 bad edges). In a and b the two pieces don't share a welded edge at all. These are the usual csg.js BSP artifacts.
- nsgo closes a, b, c, e1, e2 and f, consistent with its T-junction healing pass.
- Edge touch (d): all three return 24 triangles and volume 2.0, with one bad edge on the shared line x=1,y=1. The output is two closed boxes that touch along an edge, which is not a 2-manifold mesh.
- Sphere minus a 1e-7 rad rotation of itself (g): vibrantgio and celer return empty, and nsgo returns `ErrComplexityLimit` after about 8 ms. s1 to s3 are extra cases showing that the nsgo limit depends on mesh size: it also fails on the 960-triangle sphere minus itself (s1) and minus a shifted copy (s3), and succeeds on a 120-triangle sphere (s2).
- s3 (sphere minus shifted sphere): vibrantgio and celer return 5600 triangles, 1008 bad edges and 6 components. Their volumes agree (1.855925), but nobody checked that against an analytic value.

## Caveats

- Every library gets the same triangle meshes from `fixtures.go`, so tessellation is identical. The csg.js ports take triangles, not quads or n-gon caps, which can change split counts.
- Cylinder: 32 segments, so vertices lie on the axes. Expected volume is 0.5852710, exact for the polygonal cylinder. The cube's z faces are coplanar with the cylinder caps.
- Sphere: UV sphere, 32 by 16 (960 triangles). nsgo takes float32 positions, so its copy of the 1e-7 rotation is partly quantised. That doesn't change the result, since nsgo fails the unrotated case too.
- Expected volume for g is about 0, not exactly 0. Empty output counts as correct.
- Wall times come from one Windows machine. Treat them as orders of magnitude.
- reactivego/csg wasn't tested separately (see above).
