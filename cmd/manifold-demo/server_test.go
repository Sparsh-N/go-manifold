package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	manifold "github.com/Sparsh-N/go-manifold"
)

func testServer(concurrency int) *server {
	return newServer(models, concurrency, 20*time.Second, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func get(t *testing.T, h http.Handler, target string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", target, nil))
	return rec
}

func paramsAt(m *model, pick func(param) float64) map[string]float64 {
	vals := map[string]float64{}
	for _, p := range m.Params {
		vals[p.Name] = pick(p)
	}
	return vals
}

// Every model must build a valid, non-empty solid at its defaults and at the
// extremes of every slider.
func TestModelsBuildAcrossTheirRanges(t *testing.T) {
	s := testServer(1)
	settings := map[string]func(param) float64{
		"defaults": func(p param) float64 { return p.Default },
		"minimums": func(p param) float64 { return p.Min },
		"maximums": func(p param) float64 { return p.Max },
	}
	for _, m := range models {
		for name, pick := range settings {
			t.Run(m.Name+"/"+name, func(t *testing.T) {
				if m.Name == "gyroid" && name == "minimums" && testing.Short() {
					t.Skip("finest gyroid grid is slow")
				}
				start := time.Now()
				res, err := s.build(context.Background(), m, paramsAt(m, pick))
				if err != nil {
					t.Fatal(err)
				}
				defer res.Close()
				vol, err := res.Volume()
				if err != nil {
					t.Fatal(err)
				}
				if empty, _ := res.IsEmpty(); empty || vol <= 0 {
					t.Fatalf("empty result (volume %v)", vol)
				}
				tris, _ := res.NumTri()
				t.Logf("%d triangles, volume %.4f, %v", tris, vol, time.Since(start).Round(time.Millisecond))
			})
		}
	}
}

// The gear's topology is predictable: each hole through it adds one to the
// genus. This checks that the batch subtraction really removed every cutter.
func TestGearGenusCountsItsHoles(t *testing.T) {
	s := testServer(1)
	for _, c := range []struct{ bore, holes float64 }{{0, 0}, {0.2, 0}, {0.2, 5}, {0.1, 8}, {0, 3}} {
		p := paramsAt(gear, func(p param) float64 { return p.Default })
		p["bore"], p["holes"] = c.bore, c.holes
		res, err := s.build(context.Background(), gear, p)
		if err != nil {
			t.Fatal(err)
		}
		genus, _ := res.Genus()
		res.Close()
		want := int(c.holes)
		if c.bore > 0 {
			want++
		}
		if genus != want {
			t.Errorf("bore %v, %v holes: genus %d, want %d", c.bore, c.holes, genus, want)
		}
	}
}

func TestMeshEndpoint(t *testing.T) {
	h := testServer(2).routes()
	rec := get(t, h, "/api/mesh?model=gear&teeth=12&holes=3")
	if rec.Code != 200 {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	var st stats
	if err := json.Unmarshal([]byte(rec.Header().Get("X-Mesh-Stats")), &st); err != nil {
		t.Fatal(err)
	}
	body := rec.Body.Bytes()
	nv, nt := int(binary.LittleEndian.Uint32(body)), int(binary.LittleEndian.Uint32(body[4:]))
	if len(body) != 8+12*nv+12*nt || nv != st.Vertices || nt != st.Triangles || nt == 0 {
		t.Fatalf("body %d bytes for %d verts / %d tris (stats %d / %d)", len(body), nv, nt, st.Vertices, st.Triangles)
	}
	// Rebuild the mesh from the wire format and check it is the same solid.
	mesh := &manifold.MeshGL{NumProp: 3, VertProperties: make([]float32, 3*nv), TriVerts: make([]uint32, 3*nt)}
	binary.Read(bytes.NewReader(body[8:]), binary.LittleEndian, mesh.VertProperties)
	binary.Read(bytes.NewReader(body[8+12*nv:]), binary.LittleEndian, mesh.TriVerts)
	back, err := manifold.OfMeshGL(mesh)
	if err != nil {
		t.Fatalf("wire mesh is not a valid manifold: %v", err)
	}
	defer back.Close()
	vol, _ := back.Volume()
	if math.Abs(vol-st.Volume) > 1e-4*st.Volume {
		t.Fatalf("wire mesh volume %v, stats say %v", vol, st.Volume)
	}
	if g, _ := back.Genus(); g != 4 { // bore + 3 holes
		t.Fatalf("genus %d, want 4", g)
	}
	if st.Handles != 4 || st.Surfaces != 1 {
		t.Fatalf("stats: %d handles on %d surfaces, want 4 on 1", st.Handles, st.Surfaces)
	}
}

// Swiss cheese can leave spheres entirely inside the block. Each is a void:
// a separate inner surface, which makes Manifold's genus negative. The stats
// split that into surfaces and handles, neither of which may be negative.
func TestStatsSeparateVoidsFromHandles(t *testing.T) {
	h := testServer(2).routes()
	for _, m := range models {
		rec := get(t, h, "/api/mesh?model="+m.Name)
		var st stats
		if err := json.Unmarshal([]byte(rec.Header().Get("X-Mesh-Stats")), &st); err != nil {
			t.Fatal(m.Name, err)
		}
		if st.Handles < 0 || st.Surfaces < 1 {
			t.Errorf("%s: %d handles, %d surfaces", m.Name, st.Handles, st.Surfaces)
		}
		t.Logf("%s: %d handles, %d surfaces", m.Name, st.Handles, st.Surfaces)
	}
}

func TestSTLEndpoint(t *testing.T) {
	h := testServer(2).routes()
	rec := get(t, h, "/api/stl?model=vase&lobes=4")
	if rec.Code != 200 {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	if cd := rec.Header().Get("Content-Disposition"); !strings.Contains(cd, `filename="vase.stl"`) {
		t.Fatalf("Content-Disposition = %q", cd)
	}
	mesh, err := manifold.ReadSTL(rec.Body)
	if err != nil {
		t.Fatal(err)
	}
	m, err := manifold.OfMeshGL(mesh)
	if err != nil {
		t.Fatalf("downloaded STL is not a valid manifold: %v", err)
	}
	defer m.Close()
	if g, _ := m.Genus(); g != 0 {
		t.Fatalf("an open vase has genus 0, got %d", g)
	}
}

func TestModelsAndIndex(t *testing.T) {
	h := testServer(1).routes()
	rec := get(t, h, "/api/models")
	var got []model
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || len(got) != len(models) {
		t.Fatalf("models: %v, %d entries", err, len(got))
	}
	for i, m := range got {
		if m.Name != models[i].Name || len(m.Params) != len(models[i].Params) {
			t.Fatalf("model %d = %+v", i, m)
		}
		for _, p := range m.Params {
			if !(p.Min <= p.Default && p.Default <= p.Max) || p.Step <= 0 {
				t.Errorf("%s.%s: bad range %+v", m.Name, p.Name, p)
			}
			if p.Integer && (p.Default != math.Trunc(p.Default) || p.Step != 1) {
				t.Errorf("%s.%s: integer param with non-integer default or step", m.Name, p.Name)
			}
		}
	}
	rec = get(t, h, "/")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "importmap") {
		t.Fatalf("index: status %d", rec.Code)
	}
}

func TestBadRequests(t *testing.T) {
	h := testServer(1).routes()
	for target, code := range map[string]int{
		"/api/mesh?model=teapot":                404,
		"/api/mesh":                             404,
		"/api/mesh?model=gear&teeth=7":          400, // below min
		"/api/mesh?model=gear&teeth=12.5":       400, // not whole
		"/api/mesh?model=gear&teeth=ten":        400,
		"/api/mesh?model=gear&teeth=NaN":        400,
		"/api/mesh?model=gear&teeth=Inf":        400,
		"/api/mesh?model=gear&teeth=9&teeth=10": 400,
		"/api/mesh?model=gear&colour=red":       400,
		"/api/stl?model=gear&helix=90":          400,
	} {
		if rec := get(t, h, target); rec.Code != code {
			t.Errorf("%s: status %d, want %d (%s)", target, rec.Code, code, strings.TrimSpace(rec.Body.String()))
		}
	}
}

func TestAbortedRequestStopsTheBuild(t *testing.T) {
	s := testServer(1)
	h := s.routes()
	// The finest gyroid grid takes seconds; the client gives up after 50ms.
	q := url.Values{"model": {"gyroid"}, "edge": {"0.025"}, "radius": {"2"}}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	req := httptest.NewRequest("GET", "/api/mesh?"+q.Encode(), nil).WithContext(ctx)
	rec := httptest.NewRecorder()
	start := time.Now()
	h.ServeHTTP(rec, req)
	took := time.Since(start)
	if rec.Body.Len() != 0 {
		t.Fatalf("aborted request got a %d-byte body", rec.Body.Len())
	}
	if took > time.Second {
		t.Fatalf("handler ran %v after the client left; cancellation did not reach Manifold", took)
	}
	t.Logf("handler returned %v after start", took.Round(time.Millisecond))
	// The slot must be free again.
	if len(s.sem) != 0 {
		t.Fatalf("%d build slots still held", len(s.sem))
	}
}

func TestBuildTimeLimit(t *testing.T) {
	s := newServer(models, 1, 30*time.Millisecond, slog.New(slog.NewTextHandler(io.Discard, nil)))
	rec := get(t, s.routes(), "/api/mesh?model=gyroid&edge=0.025&radius=2")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status %d, want 503: %s", rec.Code, rec.Body)
	}
}

func TestWaitingForASlotRespectsTheContext(t *testing.T) {
	s := testServer(1)
	s.sem <- struct{}{} // every slot busy
	defer func() { <-s.sem }()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := s.build(ctx, gear, paramsAt(gear, func(p param) float64 { return p.Default })); err == nil {
		t.Fatal("build ran without a free slot")
	}
}
