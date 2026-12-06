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

func TestGenerateConfiguredBoardIsSeededConnectedAndHonorsParameters(t *testing.T) {
	first, starts, err := GenerateConfiguredRandomBoard(10, 8, 15, 5, 23)
	if err != nil {
		t.Fatal(err)
	}
	second, secondStarts, err := GenerateConfiguredRandomBoard(10, 8, 15, 5, 23)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first, second) || !reflect.DeepEqual(starts, secondStarts) {
		t.Fatal("same seed produced different benchmark boards")
	}
	if len(first.ActiveVertices) != 80-80*15/100 || len(starts) != 5 {
		t.Fatalf("unexpected board size or robot count: active=%d starts=%d", len(first.ActiveVertices), len(starts))
	}
	different, _, err := GenerateConfiguredRandomBoard(10, 8, 15, 5, 24)
	if err != nil {
		t.Fatal(err)
	}
	if reflect.DeepEqual(first.ActiveVertices, different.ActiveVertices) {
		t.Fatal("different seeds produced the same obstacles")
	}
	g, err := Build(first)
	if err != nil {
		t.Fatal(err)
	}
	if !isConnected(g, graph.VertexID(first.ActiveVertices[0])) {
		t.Fatal("generated benchmark board is disconnected")
	}
	seen := make(map[string]bool, len(starts))
	for _, start := range starts {
		if !g.HasVertex(graph.VertexID(start)) || seen[start] {
			t.Fatalf("invalid or duplicate start point %q", start)
		}
		seen[start] = true
	}
}

func TestConfiguredBoardRejectsInvalidSettings(t *testing.T) {
	for _, config := range [][4]int{{1, 3, 25, 1}, {10, 10, 91, 1}, {20, 20, 15, 341}, {10, 10, 15, 0}} {
		if _, _, err := GenerateConfiguredRandomBoard(config[0], config[1], config[2], config[3], 1); err == nil {
			t.Fatalf("expected error for %v", config)
		}
	}
}

func TestConfiguredBoardWallsAreFivePercentOfAvailableEdges(t *testing.T) {
	for _, percent := range []int{0, 15, 40} {
		spec, starts, err := GenerateConfiguredRandomBoard(25, 20, percent, 3, 42)
		if err != nil {
			t.Fatal(err)
		}
		active := make(map[string]bool, len(spec.ActiveVertices))
		for _, id := range spec.ActiveVertices {
			active[id] = true
		}
		edgeCount := 0
		for y := 0; y < spec.Rows; y++ {
			for x := 0; x < spec.Cols; x++ {
				if active[VertexID(x, y)] {
					if x+1 < spec.Cols && active[VertexID(x+1, y)] {
						edgeCount++
					}
					if y+1 < spec.Rows && active[VertexID(x, y+1)] {
						edgeCount++
					}
				}
			}
		}
		if len(spec.Walls) != edgeCount*5/100 {
			t.Fatalf("obstacles %d%%: got %d walls for %d available edges", percent, len(spec.Walls), edgeCount)
		}
		g, err := Build(spec)
		if err != nil {
			t.Fatal(err)
		}
		if !isConnected(g, graph.VertexID(starts[0])) {
			t.Fatalf("obstacles %d%%: walls disconnect the board", percent)
		}
	}
}

func BenchmarkGenerateConfiguredRandomBoard100(b *testing.B) {
	for i := 0; i < b.N; i++ {
		_, _, err := GenerateConfiguredRandomBoard(100, 100, 15, 4, int64(i))
		if err != nil {
			b.Fatal(err)
		}
	}
}

func TestConfiguredBoardTypicalSizes(t *testing.T) {
	for _, size := range []int{20, 40, 100, 300} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			board, starts, err := GenerateConfiguredRandomBoard(size, size, 15, 4, 17)
			if err != nil {
				t.Fatal(err)
			}
			if len(board.ActiveVertices) != size*size-size*size*15/100 || len(starts) != 4 {
				t.Fatalf("unexpected active cells or starts for size %d", size)
			}
		})
	}
}

func TestConfiguredBoardRemainsConnectedAcrossSeeds(t *testing.T) {
	for _, dims := range [][3]int{{20, 20, 15}, {20, 20, 50}, {20, 8, 20}, {10, 10, 90}, {4, 3, 25}} {
		for seed := int64(0); seed < 5; seed++ {
			spec, starts, err := GenerateConfiguredRandomBoard(dims[0], dims[1], dims[2], 2, seed)
			if err != nil {
				t.Fatalf("%v seed %d: %v", dims, seed, err)
			}
			g, err := Build(spec)
			if err != nil || !isConnected(g, graph.VertexID(starts[0])) {
				t.Fatalf("%v seed %d: disconnected or invalid board: %v", dims, seed, err)
			}
		}
	}
}

func TestConfiguredBoardHandlesVerySmallConnectedRemainder(t *testing.T) {
	spec, starts, err := GenerateConfiguredRandomBoard(2, 2, 75, 1, 4)
	if err != nil {
		t.Fatal(err)
	}
	if len(spec.ActiveVertices) != 1 || len(spec.Walls) != 0 || !reflect.DeepEqual(spec.ActiveVertices, starts) {
		t.Fatalf("unexpected single-cell board: %+v, starts %v", spec, starts)
	}
}

func TestConfiguredBoardWallsVaryWithSeedWithoutObstacles(t *testing.T) {
	first, _, err := GenerateConfiguredRandomBoard(20, 20, 0, 3, 1)
	if err != nil {
		t.Fatal(err)
	}
	second, _, err := GenerateConfiguredRandomBoard(20, 20, 0, 3, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Walls) == 0 || reflect.DeepEqual(first.Walls, second.Walls) {
		t.Fatal("wall placement did not change across seeds")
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
