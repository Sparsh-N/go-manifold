package manifold_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"time"

	manifold "github.com/Sparsh-N/go-manifold"
)

// Build two primitives, subtract one from the other, and measure the result.
// The sphere is wider than the cube's faces but narrower than its edges, so
// what remains is a single frame with a hole through each of the six faces.
func Example() {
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

	// Booleans are lazy: this is cheap, and errors surface on first use.
	shell, err := cube.Difference(sphere)
	if err != nil {
		log.Fatal(err)
	}
	defer shell.Close()

	vol, err := shell.Volume()
	if err != nil {
		log.Fatal(err)
	}
	genus, _ := shell.Genus()
	parts, _ := shell.Decompose()
	for _, p := range parts {
		p.Close()
	}
	fmt.Printf("volume %.2f, genus %d, pieces %d\n", vol, genus, len(parts))
	// Output: volume 0.84, genus 5, pieces 1
}

// Transforms return new handles; the receiver is never modified.
func ExampleManifold_Translate() {
	a, _ := manifold.Cube(1, 1, 1, false)
	defer a.Close()
	b, _ := a.Translate(0.5, 0, 0)
	defer b.Close()
	u, _ := a.Union(b)
	defer u.Close()

	box, _ := u.BoundingBox()
	vol, _ := u.Volume()
	fmt.Println("min", box.Min, "max", box.Max, "volume", vol)
	// Output: min {0 0 0} max {1.5 1 1} volume 1.5
}

// Draw a 2D profile and extrude it with a twist into a 3D solid.
func ExampleCrossSection_Extrude() {
	outer := manifold.Square(2, 2, true)
	defer outer.Close()
	hole := manifold.Circle(0.5, 64)
	defer hole.Close()
	profile, _ := outer.Difference(hole)
	defer profile.Close()

	// 20 slices, 90 degrees of twist, top face the same size as the bottom.
	twisted, err := profile.Extrude(3, 20, 90, manifold.Vec2{X: 1, Y: 1})
	if err != nil {
		log.Fatal(err)
	}
	defer twisted.Close()

	// Each twisted side is two flat triangles per slice, which bulge slightly
	// outward, so the volume is a little more than area × height (9.648).
	area, _ := profile.Area()
	vol, _ := twisted.Volume()
	genus, _ := twisted.Genus()
	fmt.Printf("profile area %.3f, solid volume %.3f, genus %d\n", area, vol, genus)
	// Output: profile area 3.216, solid volume 9.940, genus 1
}

// Revolve a 2D profile around the Y axis, which becomes the solid's Z axis.
func ExampleCrossSection_Revolve() {
	// A ring of square cross-section: x in [1, 2], y in [0, 1].
	sq := manifold.Square(1, 1, false)
	defer sq.Close()
	profile, _ := sq.Translate(1, 0)
	defer profile.Close()
	ring, _ := profile.Revolve(256, 360)
	defer ring.Close()

	vol, _ := ring.Volume()
	fmt.Printf("volume %.2f (exact: 3π = %.2f)\n", vol, 3*math.Pi)
	// Output: volume 9.42 (exact: 3π = 9.42)
}

// Write a solid as binary STL, then read the file back into a Manifold.
func ExampleReadSTL() {
	cyl, _ := manifold.Cylinder(2, 1, 1, 64, false)
	defer cyl.Close()

	var file bytes.Buffer
	if err := cyl.WriteSTL(&file); err != nil {
		log.Fatal(err)
	}
	mesh, err := manifold.ReadSTL(&file)
	if err != nil {
		log.Fatal(err)
	}
	back, err := manifold.OfMeshGL(mesh)
	if err != nil {
		log.Fatal(err)
	}
	defer back.Close()

	tris, _ := back.NumTri()
	vol, _ := back.Volume()
	// The volume is that of a 64-sided prism: 2 × 32·sin(2π/64) = 6.2731.
	fmt.Printf("%d triangles, volume %.4f\n", tris, vol)
	// Output: 252 triangles, volume 6.2731
}

// Turn a signed distance function into a mesh. Negative is outside.
func ExampleLevelSet() {
	// A sphere of radius 1, sampled on a 0.05 grid.
	sdf := func(p manifold.Vec3) float64 {
		return 1 - math.Sqrt(p.X*p.X+p.Y*p.Y+p.Z*p.Z)
	}
	bounds := manifold.NewBox(manifold.Vec3{X: -1.2, Y: -1.2, Z: -1.2}, manifold.Vec3{X: 1.2, Y: 1.2, Z: 1.2})
	ball, err := manifold.LevelSet(sdf, bounds, 0.05, 0, -1)
	if err != nil {
		log.Fatal(err)
	}
	defer ball.Close()

	vol, _ := ball.Volume()
	fmt.Printf("volume %.2f (exact: 4π/3 = %.2f)\n", vol, 4*math.Pi/3)
	// Output: volume 4.19 (exact: 4π/3 = 4.19)
}

// Iterate over the triangles of a mesh extracted into Go memory.
func ExampleManifold_MeshGL() {
	tet := manifold.Tetrahedron()
	defer tet.Close()
	mesh, err := tet.MeshGL()
	if err != nil {
		log.Fatal(err)
	}
	for t := range mesh.NumTri() {
		var corners [3][3]float32
		for i := range 3 {
			v := int(mesh.TriVerts[3*t+i])
			copy(corners[i][:], mesh.VertProperties[v*mesh.NumProp:])
		}
		fmt.Println(corners)
	}
	// Output:
	// [[1 -1 -1] [-1 -1 1] [-1 1 -1]]
	// [[-1 -1 1] [1 1 1] [-1 1 -1]]
	// [[1 -1 -1] [1 1 1] [-1 -1 1]]
	// [[1 1 1] [1 -1 -1] [-1 1 -1]]
}

// Bound how long an evaluation may run. Cancellation stops Manifold between
// internal steps; the cancelled tree cannot be reused, so rebuild it from its
// inputs to try again.
func ExampleManifold_StatusContext() {
	var parts []*manifold.Manifold
	for i := range 40 {
		s, _ := manifold.Sphere(1, 256)
		moved, _ := s.Translate(float64(i)*0.3, 0, 0)
		s.Close()
		parts = append(parts, moved)
	}
	defer func() {
		for _, p := range parts {
			p.Close()
		}
	}()
	big, _ := manifold.BatchBoolean(parts, manifold.Add)
	defer big.Close()

	ctx, cancel := context.WithTimeout(context.Background(), time.Millisecond)
	defer cancel()
	err := big.StatusContext(ctx)
	fmt.Println(errors.Is(err, manifold.Cancelled), errors.Is(err, context.DeadlineExceeded))
	// Output: true true
}
