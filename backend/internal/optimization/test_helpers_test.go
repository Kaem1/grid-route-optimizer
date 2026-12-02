package optimization_test

import (
	"testing"

	"grid-route-optimizer/internal/graph"
	"grid-route-optimizer/internal/grid"
)

func buildGrid(cols, rows int) *graph.Graph {
	active := make([]string, 0, cols*rows)
	for y := 0; y < rows; y++ {
		for x := 0; x < cols; x++ {
			active = append(active, grid.VertexID(x, y))
		}
	}
	g, err := grid.Build(grid.GridSpec{Cols: cols, Rows: rows, ActiveVertices: active})
	if err != nil {
		panic(err)
	}
	return g
}

func validateWalk(t *testing.T, g *graph.Graph, start graph.VertexID, walk []graph.VertexID, returnToStart bool) {
	t.Helper()
	if len(walk) == 0 || walk[0] != start {
		t.Fatalf("walk must start at %q, got %v", start, walk)
	}
	if returnToStart && walk[len(walk)-1] != start {
		t.Fatalf("returnToStart walk must end at %q, got %v", start, walk)
	}
	for i := 1; i < len(walk); i++ {
		if walk[i] == walk[i-1] {
			t.Fatalf("walk has a stationary step at index %d: %v", i, walk)
		}
		if !g.HasEdge(walk[i-1], walk[i]) {
			t.Fatalf("walk has a non-adjacent step %q -> %q", walk[i-1], walk[i])
		}
	}
}
