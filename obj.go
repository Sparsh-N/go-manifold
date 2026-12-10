package manifold

/*
#include <stdlib.h>
#include <manifold/manifoldc.h>
*/
import "C"

import (
	"bytes"
	"io"
	"runtime"
	"unsafe"
)

// readAllCString reads r and returns its content as a C string, which the
// caller frees. manifoldc parses NUL-terminated text, so content containing a
// NUL byte is rejected rather than silently truncated.
func readAllCString(op string, r io.Reader) (*C.char, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return nil, errInvalidArg(op, "input contains a NUL byte")
	}
	return C.CString(string(data)), nil
}

// ReadOBJ reads a Wavefront OBJ mesh and builds a manifold from it. The mesh
// must be closed and oriented; malformed or non-manifold input returns a
// status error.
func ReadOBJ(r io.Reader) (*Manifold, error) {
	s, err := readAllCString("ReadOBJ", r)
	if err != nil {
		return nil, err
	}
	defer C.free(unsafe.Pointer(s))
	return checked(C.manifold_read_obj(newMem(), s))
}

// ReadMeshGL64OBJ reads a Wavefront OBJ file into a MeshGL64 without
// requiring it to be manifold.
func ReadMeshGL64OBJ(r io.Reader) (*MeshGL64, error) {
	s, err := readAllCString("ReadMeshGL64OBJ", r)
	if err != nil {
		return nil, err
	}
	defer C.free(unsafe.Pointer(s))
	return meshGL64FromC(C.manifold_meshgl64_read_obj(unsafe.Pointer(C.manifold_alloc_meshgl64()), s)), nil
}

// WriteOBJ writes m to w as a Wavefront OBJ file.
func (m *Manifold) WriteOBJ(w io.Writer) error {
	if err := m.Status(); err != nil {
		return err
	}
	cb := &callback{op: "WriteOBJ"}
	err := cb.run(func(h C.uintptr_t) { cWriteOBJ(m.ptr, h) })
	runtime.KeepAlive(m)
	if err != nil {
		return err
	}
	_, err = w.Write(cb.obj)
	return err
}

// WriteOBJ writes the mesh to w as a Wavefront OBJ file.
func (mesh *MeshGL64) WriteOBJ(w io.Writer) error {
	gl, err := mesh.toC("MeshGL64.WriteOBJ")
	if err != nil {
		return err
	}
	defer C.manifold_delete_meshgl64(gl)
	cb := &callback{op: "MeshGL64.WriteOBJ"}
	if err := cb.run(func(h C.uintptr_t) { cMeshGL64WriteOBJ(gl, h) }); err != nil {
		return err
	}
	_, err = w.Write(cb.obj)
	return err
}
