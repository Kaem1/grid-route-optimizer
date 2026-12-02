package optimization_test

import (
	"errors"
	"fmt"
	"testing"

	"grid-route-optimizer/internal/graph"
	"grid-route-optimizer/internal/grid"
	"grid-route-optimizer/internal/optimization"
)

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
					if err := optimization.ValidateSolution(optimization.Problem{Graph: g, StartPoints: starts, ReturnToStart: closed}, s); err != nil {
						t.Fatal(err)
					}
				})
			}
		}
	}
}

func TestSTCRejectsUnsupportedBoards(t *testing.T) {
	wall := grid.EdgeKey("0,0", "1,0")
	specs := []grid.GridSpec{
		{Cols: 3, Rows: 1, ActiveVertices: []string{"0,0", "1,0", "2,0"}},
		{Cols: 2, Rows: 2, ActiveVertices: []string{"0,0", "1,0", "0,1", "1,1"}, Walls: []string{wall}},
		{Cols: 4, Rows: 2, ActiveVertices: []string{"0,0", "1,0", "0,1", "1,1", "2,0", "3,0", "2,1", "3,1"},
			Walls: []string{grid.EdgeKey("1,0", "2,0")}},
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
