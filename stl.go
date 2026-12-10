package manifold

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"strconv"
)

// STL support is pure Go: manifoldc has no STL functions, and STL is the
// format most 3D-printing and CAD tools exchange.

const (
	stlHeaderSize = 80
	stlTriSize    = 50 // normal + 3 vertices (12 float32) + uint16 attribute
)

// WriteSTL writes m to w as a binary STL file. It evaluates m first, so it
// returns any status error.
func (m *Manifold) WriteSTL(w io.Writer) error {
	mesh, err := m.MeshGL()
	if err != nil {
		return err
	}
	return mesh.WriteSTL(w)
}

// WriteSTL writes the mesh to w as a binary STL file: positions are the first
// three properties of each vertex, and each facet normal is computed from its
// triangle's winding (zero for a degenerate triangle).
func (m *MeshGL) WriteSTL(w io.Writer) error {
	if m.NumProp < 3 || len(m.VertProperties)%m.NumProp != 0 {
		return errInvalidArg("WriteSTL", "NumProp must be at least 3 and divide len(VertProperties)")
	}
	if len(m.TriVerts)%3 != 0 {
		return errInvalidArg("WriteSTL", "len(TriVerts) must be a multiple of 3")
	}
	nTri := len(m.TriVerts) / 3
	if uint64(nTri) > math.MaxUint32 {
		return errInvalidArg("WriteSTL", "too many triangles for STL")
	}
	nVert := uint32(m.NumVert())
	for _, v := range m.TriVerts {
		if v >= nVert {
			return errInvalidArg("WriteSTL", fmt.Sprintf("triangle vertex index %d out of range [0, %d)", v, nVert))
		}
	}

	bw := bufio.NewWriter(w)
	var header [stlHeaderSize + 4]byte
	copy(header[:], "binary STL written by github.com/Sparsh-N/go-manifold")
	binary.LittleEndian.PutUint32(header[stlHeaderSize:], uint32(nTri))
	if _, err := bw.Write(header[:]); err != nil {
		return err
	}
	var rec [stlTriSize]byte
	for t := range nTri {
		var p [3]Vec3
		for i := range p {
			o := int(m.TriVerts[3*t+i]) * m.NumProp
			p[i] = Vec3{float64(m.VertProperties[o]), float64(m.VertProperties[o+1]), float64(m.VertProperties[o+2])}
		}
		n := triNormal(p[0], p[1], p[2])
		putVec3f(rec[0:], n)
		putVec3f(rec[12:], p[0])
		putVec3f(rec[24:], p[1])
		putVec3f(rec[36:], p[2])
		// rec[48:50], the attribute byte count, stays zero.
		if _, err := bw.Write(rec[:]); err != nil {
			return err
		}
	}
	return bw.Flush()
}

func putVec3f(b []byte, v Vec3) {
	binary.LittleEndian.PutUint32(b[0:], math.Float32bits(float32(v.X)))
	binary.LittleEndian.PutUint32(b[4:], math.Float32bits(float32(v.Y)))
	binary.LittleEndian.PutUint32(b[8:], math.Float32bits(float32(v.Z)))
}

// triNormal returns the unit normal of triangle abc (counter-clockwise front
// face), or the zero vector if the triangle is degenerate.
func triNormal(a, b, c Vec3) Vec3 {
	u := Vec3{b.X - a.X, b.Y - a.Y, b.Z - a.Z}
	v := Vec3{c.X - a.X, c.Y - a.Y, c.Z - a.Z}
	n := Vec3{u.Y*v.Z - u.Z*v.Y, u.Z*v.X - u.X*v.Z, u.X*v.Y - u.Y*v.X}
	l := math.Sqrt(n.X*n.X + n.Y*n.Y + n.Z*n.Z)
	if l == 0 || math.IsNaN(l) || math.IsInf(l, 0) {
		return Vec3{}
	}
	return Vec3{n.X / l, n.Y / l, n.Z / l}
}

// ReadSTL reads a binary or ASCII STL file into an indexed mesh with
// NumProp 3. STL stores every triangle's corners separately; ReadSTL shares
// vertices whose coordinates are exactly equal, which reconnects meshes
// written by CAD tools. Pass the result to OfMeshGL to get a Manifold. If that
// reports NotManifold because a file's vertices almost (but not exactly)
// coincide, call Merge on the mesh first.
//
// A binary file is recognised by its size (84 + 50 bytes per triangle), since
// some binary files also begin with "solid".
func ReadSTL(r io.Reader) (*MeshGL, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	b := newSTLBuilder()
	if len(data) >= stlHeaderSize+4 {
		n := uint64(binary.LittleEndian.Uint32(data[stlHeaderSize:]))
		if uint64(len(data)) == stlHeaderSize+4+n*stlTriSize {
			for t := range n {
				rec := data[stlHeaderSize+4+t*stlTriSize:]
				for i := range 3 {
					o := 12 + 12*i // skip the stored normal
					b.add([3]float32{
						math.Float32frombits(binary.LittleEndian.Uint32(rec[o:])),
						math.Float32frombits(binary.LittleEndian.Uint32(rec[o+4:])),
						math.Float32frombits(binary.LittleEndian.Uint32(rec[o+8:])),
					})
				}
			}
			return b.mesh(), nil
		}
	}
	if !bytes.HasPrefix(bytes.TrimLeft(data, " \t\r\n"), []byte("solid")) {
		return nil, errInvalidArg("ReadSTL", "neither a binary STL (size does not match its triangle count) nor an ASCII STL (no leading \"solid\")")
	}
	return readASCIISTL(data, b)
}

func readASCIISTL(data []byte, b *stlBuilder) (*MeshGL, error) {
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Split(bufio.ScanWords)
	for sc.Scan() {
		if sc.Text() != "vertex" {
			continue // facet/normal/outer/loop/end* keywords and normal values
		}
		var p [3]float32
		for i := range p {
			if !sc.Scan() {
				return nil, errInvalidArg("ReadSTL", "truncated vertex")
			}
			f, err := strconv.ParseFloat(sc.Text(), 32)
			if err != nil {
				return nil, errInvalidArg("ReadSTL", fmt.Sprintf("bad vertex coordinate %q", sc.Text()))
			}
			p[i] = float32(f)
		}
		b.add(p)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if len(b.tris)%3 != 0 {
		return nil, errInvalidArg("ReadSTL", "vertex count is not a multiple of 3")
	}
	return b.mesh(), nil
}

// stlBuilder turns a triangle soup into an indexed mesh, sharing exactly equal
// positions.
type stlBuilder struct {
	index map[[3]float32]uint32
	verts []float32
	tris  []uint32
}

func newSTLBuilder() *stlBuilder { return &stlBuilder{index: map[[3]float32]uint32{}} }

func (b *stlBuilder) add(p [3]float32) {
	for i := range p {
		if p[i] == 0 {
			p[i] = 0 // -0 and +0 are the same position
		}
	}
	i, ok := b.index[p]
	if !ok {
		i = uint32(len(b.verts) / 3)
		b.index[p] = i
		b.verts = append(b.verts, p[:]...)
	}
	b.tris = append(b.tris, i)
}

func (b *stlBuilder) mesh() *MeshGL {
	return &MeshGL{NumProp: 3, VertProperties: b.verts, TriVerts: b.tris}
}
