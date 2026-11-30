package grid_test

import (
	"testing"

	"grid-route-optimizer/internal/grid"
)

func TestBuild3DConnectsVerticalNeighbors(t *testing.T) {
	g, err := grid.Build(grid.GridSpec{
		Dimensions:     3,
		Cols:           1,
		Rows:           1,
		Depth:          2,
		ActiveVertices: []string{"0,0,0", "0,0,1"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !g.HasEdge("0,0,0", "0,0,1") {
		t.Fatal("expected vertically adjacent cells to be connected")
	}
	if v, _ := g.Vertex("0,0,1"); v.Z != 1 {
		t.Fatalf("expected Z=1, got %d", v.Z)
	}
}

func TestBuild3DWallBlocksVerticalPassage(t *testing.T) {
	g, err := grid.Build(grid.GridSpec{
		Dimensions:     3,
		Cols:           1,
		Rows:           1,
		Depth:          2,
		ActiveVertices: []string{"0,0,0", "0,0,1"},
		Walls:          []string{grid.EdgeKey("0,0,0", "0,0,1")},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if g.HasEdge("0,0,0", "0,0,1") {
		t.Fatal("expected a wall to block the vertical passage")
	}
}

func TestBuild3DRejectsInvalidInput(t *testing.T) {
	cases := map[string]grid.GridSpec{
		"2D id on 3D board":  {Dimensions: 3, Cols: 2, Rows: 2, Depth: 2, ActiveVertices: []string{"0,0"}},
		"3D id on 2D board":  {Cols: 2, Rows: 2, ActiveVertices: []string{"0,0,0"}},
		"layer out of range": {Dimensions: 3, Cols: 2, Rows: 2, Depth: 2, ActiveVertices: []string{"0,0,2"}},
		"missing depth":      {Dimensions: 3, Cols: 2, Rows: 2, ActiveVertices: []string{"0,0,0"}},
		"unknown dimensions": {Dimensions: 4, Cols: 2, Rows: 2, ActiveVertices: []string{"0,0"}},
	}
	for name, spec := range cases {
		if _, err := grid.Build(spec); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestBuild2DIgnoresDepth(t *testing.T) {
	g, err := grid.Build(grid.GridSpec{Cols: 2, Rows: 1, Depth: 5, ActiveVertices: []string{"0,0", "1,0"}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !g.HasEdge("0,0", "1,0") {
		t.Fatal("expected 2D connectivity to be unchanged")
	}
}
