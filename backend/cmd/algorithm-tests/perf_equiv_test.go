package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"grid-route-optimizer/internal/graph"
	"grid-route-optimizer/internal/grid"
	"grid-route-optimizer/internal/optimization"
)

// TestPerfEquivalence writes route hashes for a fixed matrix of
// configurations to PERF_EQUIV_OUT. Comparing the file before and after an
// implementation change verifies that the search semantics are unchanged.
func TestPerfEquivalence(t *testing.T) {
	out := os.Getenv("PERF_EQUIV_OUT")
	if out == "" {
		t.Skip("PERF_EQUIV_OUT not set")
	}
	type instance struct {
		name   string
		g      *graph.Graph
		starts []graph.VertexID
		seed   int64
		iters  int
	}
	var instances []instance
	boards, err := loadBoards()
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range boards {
		instances = append(instances, instance{b.name, b.graph, b.startPoints, 1, 30})
	}
	for _, size := range []int{10, 20, 30, 50} {
		for seed := int64(1); seed <= 3; seed++ {
			iters := 20
			if size == 50 {
				iters = 8
			}
			spec, starts, err := grid.GenerateRandomBoardWithSeed(size, seed)
			if err != nil {
				t.Fatal(err)
			}
			g, err := grid.Build(spec)
			if err != nil {
				t.Fatal(err)
			}
			inst := instance{fmt.Sprintf("random-%d", size), g, nil, seed, iters}
			for _, s := range starts {
				inst.starts = append(inst.starts, graph.VertexID(s))
			}
			instances = append(instances, inst)
		}
	}
	var lines []string
	started := time.Now()
	for _, inst := range instances {
		for _, closed := range []bool{false, true} {
			for _, variant := range []string{"R", "N", "H"} {
				problem := optimization.Problem{Graph: inst.g, StartPoints: inst.starts, ReturnToStart: closed, Seed: inst.seed}
				configStart := time.Now()
				var algorithm optimization.Algorithm = optimization.OverlapOptimizer{MaxIterations: inst.iters, TimeLimit: time.Hour, DisableBaseline: variant == "N"}
				if variant == "R" {
					algorithm = optimization.DisjointOptimizer{MaxIterations: inst.iters * 20, TimeLimit: time.Hour}
				}
				solution, err := algorithm.Solve(problem)
				if err != nil {
					t.Fatalf("%s seed=%d: %v", inst.name, inst.seed, err)
				}
				h := sha256.New()
				for _, r := range solution.Routes {
					fmt.Fprintln(h, r.Vertices)
				}
				t.Logf("%s seed=%d return=%v %s %.2fs", inst.name, inst.seed, closed, variant, time.Since(configStart).Seconds())
				lines = append(lines, fmt.Sprintf("%s seed=%d return=%v variant=%s M=%d L=%d hash=%x",
					inst.name, inst.seed, closed, variant, solution.Metrics.Makespan, solution.Metrics.TotalLength, h.Sum(nil)[:8]))
			}
		}
	}
	t.Logf("%d configurations in %.1fs", len(lines), time.Since(started).Seconds())
	if err := os.WriteFile(out, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}
