// Command puregocheck smoke-tests pure-Go CSG libraries on awkward inputs.
//
// The parent process runs every (library, fixture) case in a child process
// (same binary, -child flag) so that panics and hangs are isolated and a
// hard per-case timeout can be enforced.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"os/exec"
	"strings"
	"time"
)

type CaseResult struct {
	Lib      string  `json:"lib"`
	Fixture  string  `json:"fixture"`
	Status   string  `json:"status"` // ok, error, panic, timeout
	Detail   string  `json:"detail,omitempty"`
	Metrics  Metrics `json:"metrics"`
	Expected float64 `json:"expected"`
	WallMS   float64 `json:"wall_ms"` // boolean op + output conversion, measured in child
	// For fixture d: bad edges not lying on the contact line x=1,y=1.
	BadOffContact int `json:"bad_off_contact"`
}

func main() {
	child := flag.Bool("child", false, "run a single case and print JSON")
	lib := flag.Int("lib", 0, "adapter index (child mode)")
	fix := flag.Int("fix", 0, "fixture index (child mode)")
	timeout := flag.Duration("timeout", 10*time.Second, "per-case timeout")
	flag.Parse()

	if *child {
		runChild(*lib, *fix)
		return
	}

	checkInputs()

	exe, _ := os.Executable()
	fixtures := Fixtures()
	var results []CaseResult
	for li, ad := range Adapters {
		for fi, fx := range fixtures {
			r := runParent(exe, li, fi, *timeout)
			r.Lib, r.Fixture, r.Expected = ad.Name, fx.Name, fx.Expected
			results = append(results, r)
			fmt.Fprintf(os.Stderr, "%-20s %-24s %-7s tris=%-6d vol=%.6f bad=%d %.1fms %s\n",
				r.Lib, r.Fixture, r.Status, r.Metrics.Triangles, r.Metrics.Volume, r.Metrics.BadEdges, r.WallMS, r.Detail)
		}
	}
	printTable(results)
	js, _ := json.MarshalIndent(results, "", "  ")
	os.WriteFile("results.json", js, 0o644)
}

func runParent(exe string, li, fi int, timeout time.Duration) CaseResult {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "-child", "-lib", fmt.Sprint(li), "-fix", fmt.Sprint(fi))
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	start := time.Now()
	err := cmd.Run()
	el := time.Since(start)
	if ctx.Err() == context.DeadlineExceeded {
		return CaseResult{Status: "timeout", Detail: fmt.Sprintf("killed after %v", timeout), WallMS: float64(el.Milliseconds())}
	}
	var r CaseResult
	if jerr := json.Unmarshal(out.Bytes(), &r); jerr != nil {
		msg := errb.String()
		status := "crash"
		if strings.Contains(msg, "panic") || strings.Contains(msg, "fatal error") {
			status = "panic"
		}
		first := strings.SplitN(strings.TrimSpace(msg), "\n", 2)[0]
		return CaseResult{Status: status, Detail: fmt.Sprintf("%v: %s", err, first), WallMS: float64(el.Milliseconds())}
	}
	return r
}

func runChild(li, fi int) {
	ad := Adapters[li]
	fx := Fixtures()[fi]
	// Repeat the op until >=200ms or 1000 runs have elapsed (Windows timer
	// granularity is ~0.5ms), and report the mean per-op wall time.
	start := time.Now()
	out, err := ad.Run(fx.Op, fx.A, fx.B)
	runs := 1
	for err == nil && runs < 1000 && time.Since(start) < 200*time.Millisecond {
		ad.Run(fx.Op, fx.A, fx.B)
		runs++
	}
	el := time.Since(start)
	r := CaseResult{Status: "ok", WallMS: float64(el.Microseconds()) / 1000 / float64(runs)}
	if err != nil {
		r.Status, r.Detail = "error", err.Error()
	}
	r.Metrics = CheckMesh(out)
	if strings.HasPrefix(fx.Name, "d_") {
		r.BadOffContact = badEdgesOffLine(out)
	}
	json.NewEncoder(os.Stdout).Encode(r)
}

// badEdgesOffLine counts bad edges whose endpoints are not both on x=1,y=1.
func badEdgesOffLine(m Mesh) int {
	weld := weldVertices(m.V, weldTol)
	type ek struct{ a, b int }
	cnt := map[ek][2]int{}
	for _, t := range m.T {
		w := [3]int{weld[t[0]], weld[t[1]], weld[t[2]]}
		if w[0] == w[1] || w[1] == w[2] || w[0] == w[2] {
			continue
		}
		for k := 0; k < 3; k++ {
			u, v := w[k], w[(k+1)%3]
			key := ek{min(u, v), max(u, v)}
			c := cnt[key]
			if u < v {
				c[0]++
			} else {
				c[1]++
			}
			cnt[key] = c
		}
	}
	on := func(i int) bool { p := m.V[i]; return math.Abs(p[0]-1) < 1e-6 && math.Abs(p[1]-1) < 1e-6 }
	n := 0
	for k, c := range cnt {
		if !(c[0] == 1 && c[1] == 1) && !(on(k.a) && on(k.b)) {
			n++
		}
	}
	return n
}

func checkInputs() {
	fmt.Fprintln(os.Stderr, "Input fixture self-check:")
	for _, fx := range Fixtures() {
		ma, mb := CheckMesh(fx.A), CheckMesh(fx.B)
		fmt.Fprintf(os.Stderr, "  %-24s A: tris=%d vol=%.6f bad=%d | B: tris=%d vol=%.6f bad=%d | expected=%.7f\n",
			fx.Name, ma.Triangles, ma.Volume, ma.BadEdges, mb.Triangles, mb.Volume, mb.BadEdges, fx.Expected)
	}
}

func printTable(rs []CaseResult) {
	fmt.Println("| Library | Fixture | Status | Tris | Volume | Expected | Abs err | Bad edges | Degen | Comps | Wall ms |")
	fmt.Println("|---|---|---|---|---|---|---|---|---|---|---|")
	for _, r := range rs {
		if r.Status == "timeout" || r.Status == "panic" || r.Status == "crash" {
			fmt.Printf("| %s | %s | **%s** (%s) | - | - | %.4g | - | - | - | - | %.0f |\n", r.Lib, r.Fixture, r.Status, r.Detail, r.Expected, r.WallMS)
			continue
		}
		status := r.Status
		if r.Detail != "" {
			status += " (" + r.Detail + ")"
		}
		bad := fmt.Sprint(r.Metrics.BadEdges)
		if strings.HasPrefix(r.Fixture, "d_") {
			bad += fmt.Sprintf(" (%d off contact edge)", r.BadOffContact)
		}
		fmt.Printf("| %s | %s | %s | %d | %.6f | %.6f | %s | %s | %d | %d | %.2f |\n",
			r.Lib, r.Fixture, status, r.Metrics.Triangles, r.Metrics.Volume, r.Expected,
			absErr(r.Metrics.Volume, r.Expected), bad, r.Metrics.Degenerate, r.Metrics.Components, r.WallMS)
	}
}

func absErr(got, want float64) string {
	if math.IsNaN(want) {
		return "n/a"
	}
	return fmt.Sprintf("%.2e", math.Abs(got-want))
}
