package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"strconv"
	"testing"
	"time"

	"grid-route-optimizer/internal/graph"
	"grid-route-optimizer/internal/grid"
	"grid-route-optimizer/internal/optimization"
)

// TestPerfOverlap is a manual profiling harness (PERF_SIZE, PERF_SEED, PERF_ITERS, PERF_RETURN).
func TestPerfOverlap(t *testing.T) {
	sizeText := os.Getenv("PERF_SIZE")
	if sizeText == "" {
		t.Skip("PERF_SIZE not set")
	}
	size, _ := strconv.Atoi(sizeText)
	seed, _ := strconv.ParseInt(os.Getenv("PERF_SEED"), 10, 64)
	iters, _ := strconv.Atoi(os.Getenv("PERF_ITERS"))
	spec, starts, err := grid.GenerateRandomBoardWithSeed(size, seed)
	if err != nil {
		t.Fatal(err)
	}
	g, err := grid.Build(spec)
	if err != nil {
		t.Fatal(err)
	}
	problem := optimization.Problem{Graph: g, Seed: seed, ReturnToStart: os.Getenv("PERF_RETURN") == "1"}
	for _, s := range starts {
		problem.StartPoints = append(problem.StartPoints, graph.VertexID(s))
	}
	trace := &optimization.SolveTrace{}
	started := time.Now()
	var algorithm optimization.Algorithm = optimization.OverlapOptimizer{MaxIterations: iters, TimeLimit: time.Hour, DisableBaseline: os.Getenv("PERF_ALG") != "H", Trace: trace}
	if os.Getenv("PERF_ALG") == "R" {
		algorithm = optimization.DisjointOptimizer{MaxIterations: iters, TimeLimit: time.Hour, Trace: trace}
	}
	solution, err := algorithm.Solve(problem)
	if err != nil {
		t.Fatal(err)
	}
	total := solution.Metrics.TotalLength
	h := sha256.New()
	for _, r := range solution.Routes {
		fmt.Fprintln(h, r.Vertices)
	}
	t.Logf("size=%d seed=%d iters=%d makespan=%d total=%d init=%.2fs lns=%.2fs (%.3fs/it) post=%.2fs refine=%.2fs all=%.2fs hash=%x",
		size, seed, trace.Iterations, solution.Metrics.Makespan, total, trace.InitSeconds, trace.SearchSeconds,
		trace.SearchSeconds/float64(max(1, trace.Iterations)), trace.PostSeconds, trace.RefineSeconds, time.Since(started).Seconds(), h.Sum(nil)[:6])
}
