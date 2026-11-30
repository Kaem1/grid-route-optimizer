package optimization

import (
	"reflect"
	"strings"
	"testing"

	"grid-route-optimizer/internal/graph"
	"grid-route-optimizer/internal/grid"
)

func testAssignmentGrid(t *testing.T, rows []string) (*graph.Graph, []graph.VertexID) {
	t.Helper()
	spec := grid.GridSpec{Cols: len(rows[0]), Rows: len(rows)}
	starts := make([]graph.VertexID, 2)
	for y, row := range rows {
		for x, cell := range row {
			if cell == '#' {
				continue
			}
			id := grid.VertexID(x, y)
			spec.ActiveVertices = append(spec.ActiveVertices, id)
			if cell == 'A' {
				starts[0] = graph.VertexID(id)
			}
			if cell == 'B' {
				starts[1] = graph.VertexID(id)
			}
		}
	}
	g, err := grid.Build(spec)
	if err != nil {
		t.Fatal(err)
	}
	return g, starts
}

func TestAssignmentLNSSharedCorridor(t *testing.T) {
	g, starts := testAssignmentGrid(t, []string{
		"..........", "..........", "..........", "..........", "..........", "..........",
		"####.#####", "####.#####", "####.#####", "###...####", "###A#B####",
	})
	for _, closed := range []bool{false, true} {
		problem := Problem{Graph: g, StartPoints: starts, ReturnToStart: closed}
		result, err := (AssignmentLNS{}).Solve(problem)
		if err != nil {
			t.Fatal(err)
		}
		for _, route := range result.Routes {
			room, corridor := 0, map[graph.VertexID]bool{}
			for _, id := range route.Vertices {
				v, _ := g.Vertex(id)
				if v.Y < 6 {
					room++
				}
				corridor[id] = true
			}
			for _, id := range []graph.VertexID{"4,6", "4,7", "4,8"} {
				if !corridor[id] {
					t.Fatalf("return=%v: route from %s did not use corridor %s", closed, route.StartPoint, id)
				}
			}
			if room == 0 {
				t.Fatalf("return=%v: route from %s never reached room", closed, route.StartPoint)
			}
		}
		limit := 65
		if closed {
			limit = 72
		}
		if result.Metrics.Makespan >= limit || result.Metrics.CoverageRatio != 1 {
			t.Fatalf("return=%v: unexpected metrics %+v", closed, result.Metrics)
		}
		again, err := (AssignmentLNS{}).Solve(problem)
		if err != nil || !reflect.DeepEqual(result, again) {
			t.Fatalf("return=%v: same seed is not deterministic: %v", closed, err)
		}
	}
}

func TestAssignmentPassivePruningKeepsCoverage(t *testing.T) {
	g, starts := testAssignmentGrid(t, []string{"A..B"})
	problem := Problem{Graph: g, StartPoints: starts}
	targets := []map[graph.VertexID]bool{
		{"0,0": true, "1,0": true, "2,0": true},
		{"3,0": true, "1,0": true},
	}
	router := assignmentRouter{graph: g, paths: map[graph.VertexID]shortestPaths{}}
	walks := make([][]graph.VertexID, 2)
	for i := range walks {
		var err error
		walks[i], err = router.route(starts[i], targets[i], false)
		if err != nil {
			t.Fatal(err)
		}
	}
	before := assignmentCosts(walks)
	pruned, err := pruneAssignmentTargets(&router, problem, targets, walks)
	if err != nil {
		t.Fatal(err)
	}
	if !assignmentBetter(pruned, walks) {
		t.Fatalf("passive pruning did not improve %v to %v", before, assignmentCosts(pruned))
	}
	count, _ := coverage(g, pruned)
	if count != g.VertexCount() {
		t.Fatalf("passive pruning lost coverage: %d/%d", count, g.VertexCount())
	}
}

func TestAssignmentRouterUsesTransitOutsideTargets(t *testing.T) {
	g, starts := testAssignmentGrid(t, []string{"A..B"})
	router := assignmentRouter{graph: g, paths: map[graph.VertexID]shortestPaths{}}
	walk, err := router.route(starts[0], map[graph.VertexID]bool{"3,0": true}, true)
	if err != nil {
		t.Fatal(err)
	}
	want := []graph.VertexID{"0,0", "1,0", "2,0", "3,0", "2,0", "1,0", "0,0"}
	if !reflect.DeepEqual(walk, want) {
		t.Fatalf("got %v, want %v", walk, want)
	}
}

func TestAssignmentTwoOptImprovesOpenOrder(t *testing.T) {
	g, _ := testAssignmentGrid(t, []string{"A..B"})
	router := assignmentRouter{graph: g, paths: map[graph.VertexID]shortestPaths{}}
	order := []graph.VertexID{"0,0", "3,0", "1,0", "2,0"}
	cost := func() int {
		sum := 0
		for i := 1; i < len(order); i++ {
			d, ok := router.distance(order[i-1], order[i])
			if !ok {
				t.Fatal("unreachable test vertices")
			}
			sum += d
		}
		return sum
	}
	before := cost()
	router.improveOrder(order, false)
	if after := cost(); after >= before || order[0] != "0,0" {
		t.Fatalf("2-opt did not improve %d to %d: %v", before, after, order)
	}
}

func TestAssignmentLNSSizeLimit(t *testing.T) {
	spec := grid.GridSpec{Cols: 501, Rows: 1}
	for x := 0; x < spec.Cols; x++ {
		spec.ActiveVertices = append(spec.ActiveVertices, grid.VertexID(x, 0))
	}

	g, err := grid.Build(spec)
	if err != nil {
		t.Fatal(err)
	}
	_, err = (AssignmentLNS{}).Solve(Problem{Graph: g, StartPoints: []graph.VertexID{"0,0"}})
	if err == nil || !strings.Contains(err.Error(), "at most 500") {
		t.Fatalf("expected size limit error, got %v", err)
	}
}

func BenchmarkAssignmentLNSDefaultBoard(b *testing.B) {
	spec := grid.GridSpec{Cols: 24, Rows: 16}
	for y := 0; y < spec.Rows; y++ {
		for x := 0; x < spec.Cols; x++ {
			spec.ActiveVertices = append(spec.ActiveVertices, grid.VertexID(x, y))
		}
	}
	g, err := grid.Build(spec)
	if err != nil {
		b.Fatal(err)
	}
	problem := Problem{Graph: g, StartPoints: []graph.VertexID{"0,0", "23,15"}}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		solution, err := (AssignmentLNS{}).Solve(problem)
		if err != nil {
			b.Fatal(err)
		}
		if solution.Metrics.CoverageRatio != 1 {
			b.Fatalf("coverage: %v", solution.Metrics.CoverageRatio)
		}
		b.ReportMetric(float64(solution.Metrics.Makespan), "makespan")
	}
}
