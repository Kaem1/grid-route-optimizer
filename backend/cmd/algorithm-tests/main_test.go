package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"strconv"
	"testing"
	"time"

	"grid-route-optimizer/internal/graph"
	"grid-route-optimizer/internal/grid"
	"grid-route-optimizer/internal/optimization"
	"grid-route-optimizer/internal/routes"
)

func TestExperimentRecordsSeedAndValidatedResult(t *testing.T) {
	var out bytes.Buffer
	if err := run(&out, []string{"experiment", "-size", "5", "-seed", "7", "-return", "-algorithm", "disjoint"}); err != nil {
		t.Fatal(err)
	}
	var result experimentResult
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Board != "random-5" || result.Seed != 7 || !result.Return ||
		result.Algorithm != "disjoint" || result.Robots != 1 || result.Seconds < 0 ||
		result.Makespan <= 0 || result.Shared != 0 || result.LowerBound <= 0 ||
		result.Gap != float64(result.Makespan-result.LowerBound)/float64(result.LowerBound) {
		t.Fatalf("unexpected experiment result: %+v", result)
	}
}

func TestExperimentCanReadLowerBoundWithoutSolving(t *testing.T) {
	var out bytes.Buffer
	if err := run(&out, []string{"experiment", "-size", "5", "-seed", "7", "-return", "-algorithm", "lower-bound"}); err != nil {
		t.Fatal(err)
	}
	var result experimentResult
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Algorithm != "lower-bound" || result.LowerBound <= 0 ||
		result.Makespan != 0 {
		t.Fatalf("unexpected lower-bound result: %+v", result)
	}
}

func TestExperimentRejectsInvalidSelection(t *testing.T) {
	for _, args := range [][]string{
		{"experiment", "-algorithm", "disjoint"},
		{"experiment", "-board", "rectangle", "-size", "5", "-algorithm", "disjoint"},
		{"experiment", "-board", "missing", "-algorithm", "disjoint"},
	} {
		if err := run(&bytes.Buffer{}, args); err == nil {
			t.Fatalf("expected error for %v", args)
		}
	}
}

func TestCountSharedVerticesCountsRobotsNotVisits(t *testing.T) {
	walks := []routes.Route{
		{Vertices: []graph.VertexID{"a", "a", "b", "c"}},
		{Vertices: []graph.VertexID{"b", "b", "c", "d"}},
		{Vertices: []graph.VertexID{"c"}},
	}
	if got := countSharedVertices(walks); got != 2 {
		t.Fatalf("got %d shared vertices, want 2", got)
	}
}

func TestCommandRunsEveryBoardWithBothAlgorithms(t *testing.T) {
	boards, err := loadBoards()
	if err != nil {
		t.Fatal(err)
	}

	var output bytes.Buffer
	if err := run(&output, nil); err != nil {
		t.Fatalf("run: %v\n%s", err, output.String())
	}
	rows, err := csv.NewReader(&output).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != len(boards)*2+1 {
		t.Fatalf("got %d CSV rows for %d boards, want %d", len(rows), len(boards), len(boards)*2+1)
	}
	wantHeader := []string{"board", "algorithm", "makespan", "theoretical_minimum", "difference_percent"}
	if fmt.Sprint(rows[0]) != fmt.Sprint(wantHeader) {
		t.Fatalf("unexpected CSV header: %v", rows[0])
	}

	for i, board := range boards {
		minimum := optimization.LowerBoundGlobal(optimization.Problem{
			Graph: board.graph, StartPoints: board.startPoints,
		})
		for j, algorithm := range []string{"disjoint", "hybrid"} {
			row := rows[i*2+j+1]
			if len(row) != 5 || row[0] != board.name || row[1] != algorithm {
				t.Fatalf("unexpected result row for %s/%s: %v", board.name, algorithm, row)
			}
			makespan, err := strconv.Atoi(row[2])
			if err != nil {
				t.Fatalf("makespan is not an integer: %v", row)
			}
			gotMinimum, err := strconv.Atoi(row[3])
			if err != nil || gotMinimum != minimum {
				t.Fatalf("unexpected theoretical minimum in row: %v", row)
			}
			difference, err := strconv.ParseFloat(row[4], 64)
			if err != nil {
				t.Fatalf("difference is not numeric: %v", row)
			}
			wantDifference := 100 * float64(makespan-minimum) / float64(minimum)
			if difference < 0 || difference-wantDifference > 0.011 || wantDifference-difference > 0.011 {
				t.Fatalf("incorrect percentage in row: %v, want %.2f", row, wantDifference)
			}
		}
	}
}

func TestOverlapDoesNotRegressDisjointOptimizerOnTestBoards(t *testing.T) {
	boards, err := loadBoards()
	if err != nil {
		t.Fatal(err)
	}
	for _, board := range boards {
		problem := optimization.Problem{Graph: board.graph, StartPoints: board.startPoints}
		baseline, err := (optimization.DisjointOptimizer{MaxIterations: 200, TimeLimit: time.Hour}).Solve(problem)
		if err != nil {
			t.Fatalf("%s baseline: %v", board.name, err)
		}
		overlap, err := (optimization.OverlapOptimizer{MaxIterations: 200, TimeLimit: time.Hour}).Solve(problem)
		if err != nil {
			t.Fatalf("%s overlap: %v", board.name, err)
		}
		if overlap.Metrics.Makespan > baseline.Metrics.Makespan ||
			(overlap.Metrics.Makespan == baseline.Metrics.Makespan && overlap.Metrics.TotalLength > baseline.Metrics.TotalLength) {
			t.Fatalf("%s overlap regressed: makespan/total %d/%d, baseline %d/%d",
				board.name, overlap.Metrics.Makespan, overlap.Metrics.TotalLength,
				baseline.Metrics.Makespan, baseline.Metrics.TotalLength)
		}
	}
}

func TestDoubleRoomUsesOneRobotPerRoom(t *testing.T) {
	boards, err := loadBoards()
	if err != nil {
		t.Fatal(err)
	}
	for _, board := range boards {
		if board.name != "corridor-double-room" {
			continue
		}
		solution, err := (optimization.OverlapOptimizer{MaxIterations: 400, TimeLimit: time.Hour}).Solve(optimization.Problem{
			Graph: board.graph, StartPoints: board.startPoints,
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(solution.Routes) != 2 {
			t.Fatalf("got %d routes, want 2", len(solution.Routes))
		}
		if solution.Metrics.Makespan != 47 || solution.Metrics.TotalLength != 94 {
			t.Fatalf("expected optimal makespan 47 and total length 94, got %+v", solution.Metrics)
		}
		roomCounts := make([][2]int, len(solution.Routes))
		for i, route := range solution.Routes {
			visited := make(map[graph.VertexID]bool)
			for _, vertexID := range route.Vertices {
				if visited[vertexID] {
					t.Fatalf("route %d revisits %s: %v", i, vertexID, route.Vertices)
				}
				visited[vertexID] = true
				vertex, _ := board.graph.Vertex(vertexID)
				if vertex.Y <= 4 {
					roomCounts[i][0]++
				}
				if vertex.Y >= 10 {
					roomCounts[i][1]++
				}
			}
		}
		if !((roomCounts[0][0] > roomCounts[0][1] && roomCounts[1][1] > roomCounts[1][0]) ||
			(roomCounts[1][0] > roomCounts[1][1] && roomCounts[0][1] > roomCounts[0][0])) {
			t.Fatalf("routes do not specialize in opposite rooms: upper/lower counts %v", roomCounts)
		}
		return
	}
	t.Fatal("corridor-double-room board not found")
}

func TestCommandRejectsArguments(t *testing.T) {
	if err := run(&bytes.Buffer{}, []string{"-algorithm", "disjoint"}); err == nil {
		t.Fatal("expected arguments to be rejected")
	}
}

func TestLoadRandomBoardForCommand(t *testing.T) {
	board, err := loadRandomBoard(12)
	if err != nil {
		t.Fatal(err)
	}
	if board.name != "random-12" || board.graph.VertexCount() < 108 || board.graph.VertexCount() > 144 {
		t.Fatalf("unexpected generated test board: %s (%d vertices)", board.name, board.graph.VertexCount())
	}
	if len(board.startPoints) != 3 {
		t.Fatalf("got %d start points for a 12x12 board, want 3", len(board.startPoints))
	}
	for _, start := range board.startPoints {
		if !board.graph.HasVertex(start) {
			t.Fatalf("invalid generated board start points: %v", board.startPoints)
		}
	}
	if !testGraphConnected(board.graph, board.startPoints[0]) {
		t.Fatal("generated test board is disconnected")
	}
}

func testGraphConnected(g *graph.Graph, start graph.VertexID) bool {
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

func TestValidateSolutionRejectsInvalidWalks(t *testing.T) {
	g, err := grid.Build(grid.GridSpec{
		Cols: 3, Rows: 1, ActiveVertices: []string{"0,0", "1,0", "2,0"},
	})
	if err != nil {
		t.Fatal(err)
	}
	solution := optimization.Solution{
		Routes: []routes.Route{{
			StartPoint: "0,0",
			Vertices:   []graph.VertexID{"0,0", "2,0"},
			Length:     1,
		}},
		Metrics: optimization.Metrics{
			NumberOfRoutes: 1, TotalLength: 1, Makespan: 1, CoveredVertices: 2, CoverageRatio: 1,
		},
	}
	if err := validateSolution(g, []graph.VertexID{"0,0"}, false, solution); err == nil {
		t.Fatal("expected invalid step to be rejected")
	}
}
