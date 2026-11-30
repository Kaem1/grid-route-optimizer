package optimization_test

import (
	"testing"

	"grid-route-optimizer/internal/graph"
	"grid-route-optimizer/internal/grid"
	"grid-route-optimizer/internal/optimization"
)

func buildGrid3D(cols, rows, depth int) *graph.Graph {
	active := make([]string, 0, cols*rows*depth)
	for z := 0; z < depth; z++ {
		for y := 0; y < rows; y++ {
			for x := 0; x < cols; x++ {
				active = append(active, grid.VertexID3D(x, y, z))
			}
		}
	}
	g, err := grid.Build(grid.GridSpec{Dimensions: 3, Cols: cols, Rows: rows, Depth: depth, ActiveVertices: active})
	if err != nil {
		panic(err)
	}
	return g
}

func TestAllAlgorithmsCover3DBoard(t *testing.T) {
	algorithms := []optimization.Algorithm{
		optimization.VoronoiTree{},
		optimization.WeightedVoronoi{},
		optimization.LSMCPP{},
		optimization.LSMCPPOverlap{},
	}
	for _, algorithm := range algorithms {
		for _, returnToStart := range []bool{false, true} {
			g := buildGrid3D(3, 3, 3)
			starts := []graph.VertexID{"0,0,0", "2,2,2"}

			solution, err := algorithm.Solve(optimization.Problem{Graph: g, StartPoints: starts, ReturnToStart: returnToStart})
			if err != nil {
				t.Fatalf("%s returnToStart=%v: unexpected error: %v", algorithm.Name(), returnToStart, err)
			}
			if solution.Metrics.CoverageRatio != 1.0 {
				t.Fatalf("%s returnToStart=%v: expected full coverage, got %v", algorithm.Name(), returnToStart, solution.Metrics.CoverageRatio)
			}
			for i, route := range solution.Routes {
				validateWalk(t, g, starts[i], route.Vertices, returnToStart)
			}
			if solution.Metrics.Makespan < solution.Metrics.LowerBound {
				t.Fatalf("%s returnToStart=%v: makespan %d below lower bound %d",
					algorithm.Name(), returnToStart, solution.Metrics.Makespan, solution.Metrics.LowerBound)
			}
		}
	}
}

func TestTSPBaselineCovers3DBoard(t *testing.T) {
	g := buildGrid3D(2, 2, 2)
	solution, err := optimization.TSPBaseline{}.Solve(optimization.Problem{
		Graph:         g,
		StartPoints:   []graph.VertexID{"0,0,0"},
		ReturnToStart: true,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	validateWalk(t, g, "0,0,0", solution.Routes[0].Vertices, true)
	// A 2x2x2 cube has a Hamiltonian cycle, so the optimum equals the vertex count.
	if solution.Metrics.Makespan != 8 {
		t.Fatalf("expected makespan 8, got %d", solution.Metrics.Makespan)
	}
}

func TestParityLowerBoundUses3DColoring(t *testing.T) {
	// 3x3x3 has 14 cells of one color and 13 of the other (delta=1).
	g := buildGrid3D(3, 3, 3)
	lb := optimization.LowerBoundGlobal(optimization.Problem{
		Graph:         g,
		StartPoints:   []graph.VertexID{"0,0,0"},
		ReturnToStart: true,
	})
	if lb < 28 {
		t.Fatalf("expected parity bound >= ceil((27+1)/1)=28, got %d", lb)
	}
}

func TestServiceSimulate3D(t *testing.T) {
	spec := grid.GridSpec{
		Dimensions:     3,
		Cols:           1,
		Rows:           1,
		Depth:          3,
		ActiveVertices: []string{"0,0,0", "0,0,1", "0,0,2"},
	}
	solution, err := newService().Simulate(spec, []string{"0,0,0"}, "voronoi-tree", false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if solution.Metrics.CoverageRatio != 1.0 || solution.Metrics.Makespan != 2 {
		t.Fatalf("unexpected metrics: %+v", solution.Metrics)
	}
}
