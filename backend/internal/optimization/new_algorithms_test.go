package optimization_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"grid-route-optimizer/internal/graph"
	"grid-route-optimizer/internal/grid"
	"grid-route-optimizer/internal/optimization"
)

func assertSolution(t *testing.T, g *graph.Graph, starts []graph.VertexID, closed bool, solution optimization.Solution) {
	t.Helper()
	if len(solution.Routes) != len(starts) {
		t.Fatalf("got %d routes for %d starts", len(solution.Routes), len(starts))
	}
	covered := map[graph.VertexID]bool{}
	total, max := 0, 0
	for i, route := range solution.Routes {
		if route.StartPoint != starts[i] || route.Length != len(route.Vertices)-1 {
			t.Fatalf("invalid route metadata: %+v", route)
		}
		validateWalk(t, g, starts[i], route.Vertices, closed)
		for _, v := range route.Vertices {
			covered[v] = true
		}
		total += route.Length
		if route.Length > max {
			max = route.Length
		}
	}
	if len(covered) != g.VertexCount() {
		t.Fatalf("covered %d of %d cells", len(covered), g.VertexCount())
	}
	m := solution.Metrics
	if m.CoveredVertices != len(covered) || m.CoverageRatio != 1 ||
		m.NumberOfRoutes != len(starts) || m.TotalLength != total || m.Makespan != max {
		t.Fatalf("inconsistent metrics: %+v", m)
	}
}

func TestNewAlgorithmsOddAnd3D(t *testing.T) {
	algorithms := []optimization.Algorithm{
		optimization.DARPArea{}, optimization.TreeLNS{}, optimization.MinMaxTSP{}, optimization.AssignmentLNS{},
	}
	boards := []struct {
		name   string
		g      *graph.Graph
		starts []graph.VertexID
	}{
		{"odd", buildGrid(5, 3), []graph.VertexID{"0,0", "4,2"}},
		{"3d", buildGrid3D(3, 2, 2), []graph.VertexID{"0,0,0", "2,1,1"}},
	}
	for _, board := range boards {
		for _, a := range algorithms {
			for _, closed := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%s/return=%t", board.name, a.Name(), closed), func(t *testing.T) {
					s, err := a.Solve(optimization.Problem{Graph: board.g, StartPoints: board.starts, ReturnToStart: closed})
					if err != nil {
						t.Fatal(err)
					}
					assertSolution(t, board.g, board.starts, closed, s)
				})
			}
		}
	}
}

func TestSTCCycleAndCuts(t *testing.T) {
	for _, dimensions := range [][2]int{{2, 2}, {4, 4}, {6, 4}} {
		g := buildGrid(dimensions[0], dimensions[1])
		vertices := g.Vertices()
		startLists := [][]graph.VertexID{
			{vertices[0].ID},
			{vertices[0].ID, vertices[len(vertices)-1].ID},
			{vertices[len(vertices)-1].ID, vertices[0].ID},
			{vertices[0].ID, vertices[1].ID, vertices[len(vertices)-1].ID},
		}
		for _, starts := range startLists {
			for _, closed := range []bool{false, true} {
				t.Run(fmt.Sprintf("%dx%d/%v/return=%t", dimensions[0], dimensions[1], starts, closed), func(t *testing.T) {
					s, err := (optimization.STCBalancedCuts{}).Solve(optimization.Problem{
						Graph: g, StartPoints: starts, ReturnToStart: closed,
					})
					if err != nil {
						t.Fatal(err)
					}
					assertSolution(t, g, starts, closed, s)
				})
			}
		}
	}
}

func TestTreeLNSImprovesOpenRoom(t *testing.T) {
	g := buildGrid(6, 4)
	problem := optimization.Problem{Graph: g, StartPoints: []graph.VertexID{"0,0", "5,3"}}
	baseline, err := (optimization.WeightedVoronoi{}).Solve(problem)
	if err != nil {
		t.Fatal(err)
	}
	result, err := (optimization.TreeLNS{}).Solve(problem)
	if err != nil {
		t.Fatal(err)
	}
	assertSolution(t, g, problem.StartPoints, false, result)
	if result.Metrics.Makespan >= baseline.Metrics.Makespan {
		t.Fatalf("LNS makespan %d did not improve on weighted Voronoi %d", result.Metrics.Makespan, baseline.Metrics.Makespan)
	}
}

func TestSTCRejectsUnsupportedBoards(t *testing.T) {
	wall := grid.EdgeKey("0,0", "1,0")
	specs := []grid.GridSpec{
		{Cols: 3, Rows: 1, ActiveVertices: []string{"0,0", "1,0", "2,0"}},
		{Cols: 2, Rows: 2, ActiveVertices: []string{"0,0", "1,0", "0,1", "1,1"}, Walls: []string{wall}},
		{Cols: 4, Rows: 2, ActiveVertices: []string{"0,0", "1,0", "0,1", "1,1", "2,0", "3,0", "2,1", "3,1"},
			Walls: []string{grid.EdgeKey("1,0", "2,0")}},
		{Dimensions: 3, Cols: 2, Rows: 2, Depth: 2, ActiveVertices: []string{"0,0,0", "0,0,1"}},
	}
	for _, spec := range specs {
		g, err := grid.Build(spec)
		if err != nil {
			t.Fatal(err)
		}
		_, err = (optimization.STCBalancedCuts{}).Solve(optimization.Problem{
			Graph: g, StartPoints: []graph.VertexID{graph.VertexID(spec.ActiveVertices[0])},
		})
		if !errors.Is(err, optimization.ErrUnsupportedSTC) {
			t.Fatalf("expected unsupported STC board, got %v", err)
		}
	}
}

func TestMinMaxTSPSharedCorridor(t *testing.T) {
	active := []string{}
	for y := 0; y < 6; y++ {
		for x := 0; x < 10; x++ {
			active = append(active, grid.VertexID(x, y))
		}
	}
	active = append(active, "4,6", "4,7", "4,8", "3,9", "4,9", "5,9", "3,10", "5,10")
	g, err := grid.Build(grid.GridSpec{Cols: 10, Rows: 11, ActiveVertices: active})
	if err != nil {
		t.Fatal(err)
	}
	starts := []graph.VertexID{"3,10", "5,10"}
	for _, closed := range []bool{false, true} {
		s, err := (optimization.MinMaxTSP{}).Solve(optimization.Problem{Graph: g, StartPoints: starts, ReturnToStart: closed})
		if err != nil {
			t.Fatal(err)
		}
		assertSolution(t, g, starts, closed, s)
		for _, route := range s.Routes {
			seen := map[graph.VertexID]bool{}
			for _, v := range route.Vertices {
				seen[v] = true
			}
			for _, v := range []graph.VertexID{"4,6", "4,7", "4,8"} {
				if !seen[v] {
					t.Fatalf("return=%v: route from %s does not share corridor %s", closed, route.StartPoint, v)
				}
			}
		}
		if s.Metrics.Makespan >= 65 {
			t.Fatalf("return=%v: makespan %d did not improve on open baseline 65", closed, s.Metrics.Makespan)
		}
	}
}

func TestNewAlgorithmsDisconnectedAndInvalid(t *testing.T) {
	spec := grid.GridSpec{Cols: 4, Rows: 1, ActiveVertices: []string{"0,0", "1,0", "3,0"}}
	g, err := grid.Build(spec)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range []optimization.Algorithm{optimization.DARPArea{}, optimization.TreeLNS{}, optimization.MinMaxTSP{}, optimization.AssignmentLNS{}} {
		_, err := a.Solve(optimization.Problem{Graph: g, StartPoints: []graph.VertexID{"0,0"}})
		if err == nil || !strings.Contains(err.Error(), "unreachable") {
			t.Fatalf("%s: expected unreachable error, got %v", a.Name(), err)
		}
		starts := []graph.VertexID{"0,0", "3,0"}
		s, err := a.Solve(optimization.Problem{Graph: g, StartPoints: starts})
		if err != nil {
			t.Fatalf("%s: %v", a.Name(), err)
		}
		assertSolution(t, g, starts, false, s)
		_, err = a.Solve(optimization.Problem{Graph: g})
		if err == nil {
			t.Fatalf("%s: expected missing start error", a.Name())
		}
	}
}

func TestMinMaxTSPSizeLimit(t *testing.T) {
	g := buildGrid(301, 1)
	_, err := (optimization.MinMaxTSP{}).Solve(optimization.Problem{Graph: g, StartPoints: []graph.VertexID{"0,0"}})
	if err == nil || !strings.Contains(err.Error(), "at most 300") {
		t.Fatalf("expected size limit error, got %v", err)
	}
}
