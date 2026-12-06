package optimization_test

import (
	"testing"
	"time"

	"grid-route-optimizer/internal/grid"
	"grid-route-optimizer/internal/optimization"
)

func newService() *optimization.Service {
	registry := optimization.NewRegistry(optimization.DisjointOptimizer{})
	return optimization.NewService(registry)
}

func TestBenchmarkOverlapVariantsKeepDistinctBaselineBehavior(t *testing.T) {
	spec := grid.GridSpec{Cols: 2, Rows: 2, ActiveVertices: []string{"0,0", "1,0", "0,1", "1,1"}}
	for _, test := range []struct {
		name         string
		wantBaseline bool
	}{
		{optimization.PureOverlapAlgorithm, false},
		{"hybrid", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			trace := &optimization.SolveTrace{}
			service := optimization.NewService(optimization.NewRegistry(optimization.OverlapOptimizer{MaxIterations: 1, Trace: trace}))
			_, err := service.SimulateWithOptions(spec, []string{"0,0", "1,1"}, test.name, false, 1, time.Second)
			if err != nil {
				t.Fatal(err)
			}
			if (trace.Baseline != nil) != test.wantBaseline {
				t.Fatalf("baseline trace present = %t, want %t", trace.Baseline != nil, test.wantBaseline)
			}
		})
	}
}

func TestServiceSimulateHappyPath(t *testing.T) {
	spec := grid.GridSpec{
		Cols:           2,
		Rows:           1,
		ActiveVertices: []string{"0,0", "1,0"},
	}

	solution, err := newService().Simulate(spec, []string{"0,0"}, "disjoint", false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(solution.Routes) != 1 {
		t.Fatalf("expected one route, got %d", len(solution.Routes))
	}
}

func TestServiceSimulateRejectsUnknownAlgorithm(t *testing.T) {
	spec := grid.GridSpec{Cols: 1, Rows: 1, ActiveVertices: []string{"0,0"}}
	_, err := newService().Simulate(spec, []string{"0,0"}, "does-not-exist", false)
	if err == nil {
		t.Fatal("expected an error for an unknown algorithm")
	}
}

func TestServiceSimulateRejectsStartPointOutsideBoard(t *testing.T) {
	spec := grid.GridSpec{Cols: 2, Rows: 1, ActiveVertices: []string{"0,0"}}
	_, err := newService().Simulate(spec, []string{"1,0"}, "disjoint", false)
	if err == nil {
		t.Fatal("expected an error for a start point that is not an active cell")
	}
}

func TestServiceSimulateRejectsEmptyStartPoints(t *testing.T) {
	spec := grid.GridSpec{Cols: 1, Rows: 1, ActiveVertices: []string{"0,0"}}
	_, err := newService().Simulate(spec, nil, "disjoint", false)
	if err == nil {
		t.Fatal("expected an error when no start points are provided")
	}
}
