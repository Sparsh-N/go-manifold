package manifold

/*
#include <manifold/manifoldc.h>
*/
import "C"

import (
	"errors"
	"fmt"
)

// ErrClosed is returned when a method is called on a Manifold that has been
// closed (or on a nil *Manifold).
var ErrClosed = errors.New("manifold: use of closed Manifold")

// ErrInvalidArgument is wrapped by errors for input that the binding rejects
// in Go before calling C, because Manifold would read out of bounds or hit
// undefined behaviour instead of returning a status (for example a MeshGL
// whose slices have inconsistent lengths).
var ErrInvalidArgument = errors.New("manifold: invalid argument")

func errInvalidArg(op, msg string) error {
	return fmt.Errorf("manifold: %s: %s: %w", op, msg, ErrInvalidArgument)
}

// PanicError is returned when a Go callback (warp, SDF, property or OBJ
// writer function) panics. The panic is recovered inside the callback,
// because unwinding a Go panic through C++ frames would crash the process;
// the operation's result is discarded.
type PanicError struct {
	Op    string
	Value any
}

func (e *PanicError) Error() string {
	return fmt.Sprintf("manifold: %s: callback panicked: %v", e.Op, e.Value)
}

// Error is a non-OK status reported by Manifold (ManifoldError in the C API).
// Compare with errors.Is, for example errors.Is(err, InvalidConstruction).
type Error int

// Status codes from manifoldc's ManifoldError enum (v3.5.5).
const (
	NonFiniteVertex             Error = C.MANIFOLD_NON_FINITE_VERTEX
	NotManifold                 Error = C.MANIFOLD_NOT_MANIFOLD
	VertexIndexOutOfBounds      Error = C.MANIFOLD_VERTEX_INDEX_OUT_OF_BOUNDS
	PropertiesWrongLength       Error = C.MANIFOLD_PROPERTIES_WRONG_LENGTH
	MissingPositionProperties   Error = C.MANIFOLD_MISSING_POSITION_PROPERTIES
	MergeVectorsDifferentLength Error = C.MANIFOLD_MERGE_VECTORS_DIFFERENT_LENGTHS
	MergeIndexOutOfBounds       Error = C.MANIFOLD_MERGE_INDEX_OUT_OF_BOUNDS
	TransformWrongLength        Error = C.MANIFOLD_TRANSFORM_WRONG_LENGTH
	RunIndexWrongLength         Error = C.MANIFOLD_RUN_INDEX_WRONG_LENGTH
	FaceIDWrongLength           Error = C.MANIFOLD_FACE_ID_WRONG_LENGTH
	InvalidConstruction         Error = C.MANIFOLD_INVALID_CONSTRUCTION
	ResultTooLarge              Error = C.MANIFOLD_RESULT_TOO_LARGE
	InvalidTangents             Error = C.MANIFOLD_INVALID_TANGENTS
	Cancelled                   Error = C.MANIFOLD_CANCELLED
)

var errorNames = map[Error]string{
	NonFiniteVertex:             "non-finite vertex",
	NotManifold:                 "not manifold",
	VertexIndexOutOfBounds:      "vertex index out of bounds",
	PropertiesWrongLength:       "properties wrong length",
	MissingPositionProperties:   "missing position properties",
	MergeVectorsDifferentLength: "merge vectors different lengths",
	MergeIndexOutOfBounds:       "merge index out of bounds",
	TransformWrongLength:        "transform wrong length",
	RunIndexWrongLength:         "run index wrong length",
	FaceIDWrongLength:           "face ID wrong length",
	InvalidConstruction:         "invalid construction",
	ResultTooLarge:              "result too large",
	InvalidTangents:             "invalid tangents",
	Cancelled:                   "cancelled",
}

func (e Error) Error() string {
	if name, ok := errorNames[e]; ok {
		return "manifold: " + name
	}
	return fmt.Sprintf("manifold: unknown error %d", int(e))
}

// statusErr converts a C status to a Go error; MANIFOLD_NO_ERROR becomes nil.
func statusErr(st C.ManifoldError) error {
	if st == C.MANIFOLD_NO_ERROR {
		return nil
	}
	return Error(st)
}
