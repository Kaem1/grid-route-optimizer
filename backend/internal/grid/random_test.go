package grid

import (
	"fmt"
	"reflect"
	"testing"

	"grid-route-optimizer/internal/graph"
)

func TestGenerateRandomBoardIsDeterministicAndConnected(t *testing.T) {
	for _, size := range []int{2, 5, 6, 10, 12, 24, 80, MaxRandomBoardSize} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			first, firstStarts, err := GenerateRandomBoardWithSeed(size, 42)
			if err != nil {
				t.Fatal(err)
			}
			second, secondStarts, err := GenerateRandomBoardWithSeed(size, 42)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(first, second) || !reflect.DeepEqual(firstStarts, secondStarts) {
				t.Fatal("same seed produced different boards")
			}
			if first.Cols != size || first.Rows != size {
				t.Fatalf("got %dx%d board, want %dx%d", first.Cols, first.Rows, size, size)
			}
			if len(first.ActiveVertices) < size*size*3/4 ||
				(size >= 6 && len(first.ActiveVertices) >= size*size) {
				t.Fatalf("unexpected active-cell count %d for size %d", len(first.ActiveVertices), size)
			}
			g, err := Build(first)
			if err != nil {
				t.Fatal(err)
			}
			if g.VertexCount() != len(first.ActiveVertices) {
				t.Fatalf("graph has %d vertices, want %d", g.VertexCount(), len(first.ActiveVertices))
			}
			if !isConnected(g, graph.VertexID(first.ActiveVertices[0])) {
				t.Fatal("generated board is disconnected")
			}
			wantStarts := (size + 4) / 5
			if len(firstStarts) != wantStarts {
				t.Fatalf("got %d start points for size %d, want %d", len(firstStarts), size, wantStarts)
			}
			seenStarts := make(map[string]bool, len(firstStarts))
			for _, start := range firstStarts {
				if !g.HasVertex(graph.VertexID(start)) || seenStarts[start] {
					t.Fatalf("invalid or duplicate start point %q", start)
				}
				seenStarts[start] = true
			}
		})
	}
}

func TestRandomStartPointsVaryBetweenSeeds(t *testing.T) {
	positions := make(map[string]bool)
	for seed := int64(1); seed <= 16; seed++ {
		_, starts, err := GenerateRandomBoardWithSeed(5, seed)
		if err != nil {
			t.Fatal(err)
		}
		positions[starts[0]] = true
	}
	if len(positions) < 2 {
		t.Fatal("start point did not vary across random seeds")
	}
}

func isConnected(g *graph.Graph, start graph.VertexID) bool {
	visited := map[graph.VertexID]bool{start: true}
	queue := []graph.VertexID{start}
	for head := 0; head < len(queue); head++ {
		for _, neighbor := range g.Neighbors(queue[head]) {
			if !visited[neighbor] {
				visited[neighbor] = true
				queue = append(queue, neighbor)
			}
		}
	}
	return len(visited) == g.VertexCount()
}

func TestGenerateRandomBoardRejectsInvalidSizes(t *testing.T) {
	for _, size := range []int{0, 1, MaxRandomBoardSize + 1} {
		if _, _, err := GenerateRandomBoardWithSeed(size, 1); err == nil {
			t.Errorf("size %d: expected an error", size)
		}
	}
}
