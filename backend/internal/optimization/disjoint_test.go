package optimization_test

import (
	"reflect"
	"testing"

	"grid-route-optimizer/internal/graph"
	"grid-route-optimizer/internal/optimization"
	"grid-route-optimizer/internal/routes"
)

func TestDisjointOptimizerSingleVertex(t *testing.T) {
	g := graph.New()
	g.AddVertex(graph.Vertex{ID: "0,0", X: 0, Y: 0})

	solution, err := optimization.DisjointOptimizer{}.Solve(optimization.Problem{
		Graph:       g,
		StartPoints: []graph.VertexID{"0,0"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(solution.Routes) != 1 || len(solution.Routes[0].Vertices) != 1 {
		t.Fatalf("expected a single-vertex walk, got %+v", solution.Routes)
	}
}

func TestDisjointOptimizerRejectsUnreachableCell(t *testing.T) {
	g := graph.New()
	g.AddVertex(graph.Vertex{ID: "0,0", X: 0, Y: 0})
	g.AddVertex(graph.Vertex{ID: "5,5", X: 5, Y: 5})

	_, err := optimization.DisjointOptimizer{}.Solve(optimization.Problem{
		Graph:       g,
		StartPoints: []graph.VertexID{"0,0"},
	})
	if err == nil {
		t.Fatal("expected an error for a cell unreachable from every start")
	}
}

func TestDisjointOptimizerRejectsDuplicateStarts(t *testing.T) {
	_, err := optimization.DisjointOptimizer{}.Solve(optimization.Problem{
		Graph:       buildGrid(3, 3),
		StartPoints: []graph.VertexID{"0,0", "0,0"},
	})
	if err == nil {
		t.Fatal("expected an error for duplicate start points")
	}
}

func TestDisjointOptimizerCoversMultiRobotGrid(t *testing.T) {
	for _, returnToStart := range []bool{false, true} {
		g := buildGrid(6, 5)
		starts := []graph.VertexID{"0,0", "5,4", "5,0"}
		problem := optimization.Problem{Graph: g, StartPoints: starts, ReturnToStart: returnToStart}

		solution, err := optimization.DisjointOptimizer{}.Solve(problem)
		if err != nil {
			t.Fatalf("returnToStart=%v: unexpected error: %v", returnToStart, err)
		}
		if err := optimization.ValidateSolution(problem, solution); err != nil {
			t.Fatalf("returnToStart=%v: %v", returnToStart, err)
		}
		if solution.Metrics.CoverageRatio != 1.0 {
			t.Fatalf("returnToStart=%v: expected full coverage, got %v", returnToStart, solution.Metrics.CoverageRatio)
		}
		if solution.Metrics.Makespan < solution.Metrics.LowerBound {
			t.Fatalf("returnToStart=%v: makespan %d below lower bound %d", returnToStart, solution.Metrics.Makespan, solution.Metrics.LowerBound)
		}
	}
}

func TestDisjointOptimizerIsDeterministic(t *testing.T) {
	problem := optimization.Problem{
		Graph:       buildGrid(5, 5),
		StartPoints: []graph.VertexID{"0,0", "4,4"},
		Seed:        42,
	}

	first, err := optimization.DisjointOptimizer{}.Solve(problem)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	second, err := optimization.DisjointOptimizer{}.Solve(problem)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !reflect.DeepEqual(first.Routes, second.Routes) {
		t.Fatalf("expected identical routes across runs, got %v vs %v", first.Routes, second.Routes)
	}
}

// With every agent starting in the same corner, the BFS partition is badly
// unbalanced; LNS must do at least as well as no iterations at all.
func TestDisjointOptimizerImprovesInitialPartition(t *testing.T) {
	problem := optimization.Problem{
		Graph:       buildGrid(10, 4),
		StartPoints: []graph.VertexID{"0,0", "1,0", "2,0"},
		Seed:        1,
	}

	initial, err := optimization.DisjointOptimizer{MaxIterations: 1, TimeLimit: 1}.Solve(problem)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	result, err := optimization.DisjointOptimizer{MaxIterations: 3000}.Solve(problem)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Metrics.Makespan > initial.Metrics.Makespan {
		t.Fatalf("LNS makespan %d worse than initial %d", result.Metrics.Makespan, initial.Metrics.Makespan)
	}
}

func TestValidatePartition(t *testing.T) {
	g := buildGrid(3, 1)
	starts := []graph.VertexID{"0,0", "2,0"}

	ok := []map[graph.VertexID]bool{{"0,0": true, "1,0": true}, {"2,0": true}}
	if err := optimization.ValidatePartition(g, starts, ok); err != nil {
		t.Fatalf("valid partition rejected: %v", err)
	}
	overlap := []map[graph.VertexID]bool{{"0,0": true, "1,0": true}, {"2,0": true, "1,0": true}}
	if optimization.ValidatePartition(g, starts, overlap) == nil {
		t.Fatal("overlapping partition accepted")
	}
	missing := []map[graph.VertexID]bool{{"0,0": true}, {"2,0": true}}
	if optimization.ValidatePartition(g, starts, missing) == nil {
		t.Fatal("partition with unassigned cell accepted")
	}
	disconnected := []map[graph.VertexID]bool{{"0,0": true, "2,0": true}, {"1,0": true}}
	if optimization.ValidatePartition(g, starts, disconnected) == nil {
		t.Fatal("partition not containing a start accepted")
	}
}

func TestValidateSolutionRejectsBadRoutes(t *testing.T) {
	g := buildGrid(3, 1)
	problem := optimization.Problem{Graph: g, StartPoints: []graph.VertexID{"0,0"}, ReturnToStart: true}

	cases := map[string][]graph.VertexID{
		"jump":         {"0,0", "2,0", "1,0", "0,0"},
		"no return":    {"0,0", "1,0", "2,0"},
		"missing cell": {"0,0", "1,0", "0,0"},
		"wrong start":  {"1,0", "0,0", "1,0", "2,0", "1,0"},
	}
	for name, path := range cases {
		solution := optimization.Solution{Routes: []routes.Route{{StartPoint: "0,0", Vertices: path, Length: len(path) - 1}}}
		if optimization.ValidateSolution(problem, solution) == nil {
			t.Errorf("%s: invalid solution accepted", name)
		}
	}

	good := []graph.VertexID{"0,0", "1,0", "2,0", "1,0", "0,0"}
	solution := optimization.Solution{Routes: []routes.Route{{StartPoint: "0,0", Vertices: good, Length: 4}}}
	if err := optimization.ValidateSolution(problem, solution); err != nil {
		t.Errorf("valid solution rejected: %v", err)
	}
}
