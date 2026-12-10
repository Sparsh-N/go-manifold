package main

import (
	"bufio"
	"context"
	"embed"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"time"

	manifold "github.com/Sparsh-N/go-manifold"
)

//go:embed static
var static embed.FS

type server struct {
	models map[string]*model
	list   []*model
	// sem bounds how many builds run at once. Manifold work is CPU-bound
	// and runs in cgo calls the Go scheduler cannot preempt, so more builds
	// than cores would only make every request slower.
	sem       chan struct{}
	buildTime time.Duration // per-build limit
	log       *slog.Logger
}

func newServer(ms []*model, concurrency int, buildTime time.Duration, log *slog.Logger) *server {
	s := &server{models: map[string]*model{}, list: ms, sem: make(chan struct{}, concurrency), buildTime: buildTime, log: log}
	for _, m := range ms {
		s.models[m.Name] = m
	}
	return s
}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	sub, _ := fs.Sub(static, "static")
	mux.Handle("GET /", http.FileServerFS(sub))
	mux.HandleFunc("GET /api/models", s.handleModels)
	mux.HandleFunc("GET /api/mesh", s.handleMesh)
	mux.HandleFunc("GET /api/stl", s.handleSTL)
	return mux
}

func (s *server) handleModels(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(s.list)
}

// httpError is an error with the status code to report it with.
type httpError struct {
	code int
	msg  string
}

func (e *httpError) Error() string { return e.msg }

func badRequest(format string, a ...any) error {
	return &httpError{http.StatusBadRequest, fmt.Sprintf(format, a...)}
}

// parse resolves the model and its parameters from the query string.
// Missing parameters take their defaults; anything else unexpected is an
// error rather than silently ignored.
func (s *server) parse(r *http.Request) (*model, map[string]float64, error) {
	q := r.URL.Query()
	name := q.Get("model")
	m, ok := s.models[name]
	if !ok {
		return nil, nil, &httpError{http.StatusNotFound, fmt.Sprintf("unknown model %q", name)}
	}
	known := map[string]bool{"model": true}
	vals := map[string]float64{}
	for _, p := range m.Params {
		known[p.Name] = true
		vals[p.Name] = p.Default
		raw, ok := q[p.Name]
		if !ok {
			continue
		}
		if len(raw) != 1 {
			return nil, nil, badRequest("%s: given %d times", p.Name, len(raw))
		}
		v, err := strconv.ParseFloat(raw[0], 64)
		if err != nil || math.IsNaN(v) {
			return nil, nil, badRequest("%s: %q is not a number", p.Name, raw[0])
		}
		if v < p.Min || v > p.Max {
			return nil, nil, badRequest("%s: %v is outside [%v, %v]", p.Name, v, p.Min, p.Max)
		}
		if p.Integer && v != math.Trunc(v) {
			return nil, nil, badRequest("%s: %v is not a whole number", p.Name, v)
		}
		vals[p.Name] = v
	}
	for k := range q {
		if !known[k] {
			return nil, nil, badRequest("unknown parameter %q for model %s", k, name)
		}
	}
	return m, vals, nil
}

// build runs one model under the request's context: it waits for a build
// slot, builds, and forces evaluation with StatusContext. If the client goes
// away (the page cancels stale requests whenever a slider moves) or the
// build time limit passes, Manifold stops at its next cancellation check.
func (s *server) build(ctx context.Context, m *model, params map[string]float64) (*manifold.Manifold, error) {
	ctx, cancel := context.WithTimeout(ctx, s.buildTime)
	defer cancel()
	select {
	case s.sem <- struct{}{}:
		defer func() { <-s.sem }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	result, err := m.Build(ctx, params)
	if err == nil {
		if err = result.StatusContext(ctx); err != nil {
			result.Close()
		}
	}
	if err != nil {
		if ctx.Err() != nil && !errors.Is(err, ctx.Err()) {
			// Eager builders (LevelSet) report a bare Cancelled; attach the
			// reason, so a timeout can be told apart from a failure.
			err = fmt.Errorf("%w (%w)", err, context.Cause(ctx))
		}
		return nil, err
	}
	return result, nil
}

type stats struct {
	Volume      float64 `json:"volume"`
	SurfaceArea float64 `json:"surfaceArea"`
	// Surfaces counts connected surfaces: the outside plus one per internal
	// void or separate piece. Handles is the total number of through-holes
	// over all surfaces. Manifold's Genus folds both into one number
	// (1 - Surfaces + Handles), which goes negative once there are voids.
	Surfaces    int           `json:"surfaces"`
	Handles     int           `json:"handles"`
	Triangles   int           `json:"triangles"`
	Vertices    int           `json:"vertices"`
	Min         manifold.Vec3 `json:"min"`
	Max         manifold.Vec3 `json:"max"`
	BuildMillis float64       `json:"buildMillis"`
}

func measure(m *manifold.Manifold, mesh *manifold.MeshGL, took time.Duration) (stats, error) {
	var st stats
	var err error
	if st.Volume, err = m.Volume(); err != nil {
		return st, err
	}
	if st.SurfaceArea, err = m.SurfaceArea(); err != nil {
		return st, err
	}
	genus, err := m.Genus()
	if err != nil {
		return st, err
	}
	parts, err := m.Decompose()
	if err != nil {
		return st, err
	}
	for _, p := range parts {
		p.Close()
	}
	st.Surfaces = len(parts)
	st.Handles = genus + st.Surfaces - 1
	box, err := m.BoundingBox()
	if err != nil {
		return st, err
	}
	st.Min, st.Max = box.Min, box.Max
	if box.Min.X > box.Max.X { // empty
		st.Min, st.Max = manifold.Vec3{}, manifold.Vec3{}
	}
	st.Triangles, st.Vertices = mesh.NumTri(), mesh.NumVert()
	st.BuildMillis = float64(took.Microseconds()) / 1000
	return st, nil
}

// handleMesh responds with the mesh in a compact little-endian binary form
// the page uploads straight into WebGL buffers:
//
//	uint32 vertex count, uint32 triangle count,
//	float32 x, y, z per vertex, uint32 three indices per triangle.
//
// Statistics travel as JSON in the X-Mesh-Stats header.
func (s *server) handleMesh(w http.ResponseWriter, r *http.Request) {
	s.serve(w, r, func(m *manifold.Manifold, name string, took time.Duration) error {
		mesh, err := m.MeshGL()
		if err != nil {
			return err
		}
		st, err := measure(m, mesh, took)
		if err != nil {
			return err
		}
		hdr, _ := json.Marshal(st)
		w.Header().Set("X-Mesh-Stats", string(hdr))
		w.Header().Set("Content-Type", "application/octet-stream")
		nv, nt := mesh.NumVert(), mesh.NumTri()
		w.Header().Set("Content-Length", strconv.Itoa(8+12*nv+12*nt))
		bw := bufio.NewWriter(w)
		binary.Write(bw, binary.LittleEndian, [2]uint32{uint32(nv), uint32(nt)})
		pos := make([]float32, 0, 3*nv)
		for v := range nv {
			pos = append(pos, mesh.VertProperties[v*mesh.NumProp:v*mesh.NumProp+3]...)
		}
		binary.Write(bw, binary.LittleEndian, pos)
		binary.Write(bw, binary.LittleEndian, mesh.TriVerts)
		return bw.Flush()
	})
}

func (s *server) handleSTL(w http.ResponseWriter, r *http.Request) {
	s.serve(w, r, func(m *manifold.Manifold, name string, took time.Duration) error {
		w.Header().Set("Content-Type", "model/stl")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.stl"`, name))
		return m.WriteSTL(w)
	})
}

// serve parses, builds and logs a request, then hands the evaluated result
// to write.
func (s *server) serve(w http.ResponseWriter, r *http.Request, write func(m *manifold.Manifold, name string, took time.Duration) error) {
	start := time.Now()
	mdl, params, err := s.parse(r)
	if err != nil {
		var he *httpError
		errors.As(err, &he)
		http.Error(w, he.msg, he.code)
		return
	}
	result, err := s.build(r.Context(), mdl, params)
	took := time.Since(start)
	log := s.log.With("path", r.URL.Path, "model", mdl.Name, "ms", took.Milliseconds())
	switch {
	case err == nil:
	case r.Context().Err() != nil:
		// The page abandoned this request for a newer one; nobody is
		// listening, so there is nothing to send.
		log.Info("cancelled by client")
		return
	case errors.Is(err, context.DeadlineExceeded):
		log.Warn("build time limit exceeded")
		http.Error(w, fmt.Sprintf("build took longer than %v", s.buildTime), http.StatusServiceUnavailable)
		return
	default:
		log.Error("build failed", "err", err)
		http.Error(w, "build failed: "+err.Error(), http.StatusUnprocessableEntity)
		return
	}
	defer result.Close()
	if err := write(result, mdl.Name, took); err != nil {
		log.Error("write failed", "err", err)
		return
	}
	log.Info("built")
}
