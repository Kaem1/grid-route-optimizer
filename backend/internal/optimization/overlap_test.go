package optimization

import (
	"fmt"
	"reflect"
	"testing"
	"time"

	"grid-route-optimizer/internal/graph"
	"grid-route-optimizer/internal/grid"
)

func overlapTestGrid(t *testing.T, rows []string) (*graph.Graph, []graph.VertexID) {
	t.Helper()
	spec := grid.GridSpec{Cols: len(rows[0]), Rows: len(rows)}
	starts := make([]graph.VertexID, 0)
	for y, row := range rows {
		for x, cell := range row {
			if cell == '#' {
				continue
			}
			id := grid.VertexID(x, y)
			spec.ActiveVertices = append(spec.ActiveVertices, id)
			if cell == 'A' || cell == 'B' {
				starts = append(starts, graph.VertexID(id))
			}
		}
	}
	g, err := grid.Build(spec)
	if err != nil {
		t.Fatal(err)
	}
	return g, starts
}

func TestOverlapWalkUsesUnassignedTransitAndShortestReturn(t *testing.T) {
	g, _ := overlapTestGrid(t, []string{"....."})
	targets := map[graph.VertexID]bool{"2,0": true, "4,0": true}
	for _, closed := range []bool{false, true} {
		walk, err := overlapWalk(g, "0,0", targets, closed)
		if err != nil {
			t.Fatal(err)
		}
		want := []graph.VertexID{"0,0", "1,0", "2,0", "3,0", "4,0"}
		if closed {
			want = append(want, "3,0", "2,0", "1,0", "0,0")
		}
		if !reflect.DeepEqual(walk, want) {
			t.Fatalf("closed=%t: got %v, want %v", closed, walk, want)
		}
	}
}

func TestOptimizeOverlapWalksKeepsSoleCoverOfTransitVertex(t *testing.T) {
	rows := make([]string, 20)
	for y := range rows {
		rows[y] = "............................."
	}
	g, _ := overlapTestGrid(t, rows)
	starts := []graph.VertexID{"0,0", "5,5"}
	// Robot 0 detours through (0,1),(1,1) which are only targets of robot 1;
	// robot 1 has more than 512 targets, so its walk is kept as is and does
	// not visit them (as after loop pruning).
	targets := []map[graph.VertexID]bool{{"0,0": true, "1,0": true}, {}}
	for _, v := range g.Vertices() {
		if v.ID != "0,0" && v.ID != "1,0" {
			targets[1][v.ID] = true
		}
	}
	walks := [][]graph.VertexID{{"0,0", "0,1", "1,1", "1,0"}, {"5,5"}}
	optimized, err := optimizeOverlapWalksWithSearch(g, starts, targets, walks, false, newOverlapPathSearch(g, starts))
	if err != nil {
		t.Fatal(err)
	}
	for _, walk := range walks {
		for _, v := range walk {
			if !walkContains(optimized[0], v) && !walkContains(optimized[1], v) {
				t.Fatalf("vertex %s lost its only visit: %v", v, optimized)
			}
		}
	}
}

func TestOptimizeOverlapWalkReordersTargets(t *testing.T) {
	g, starts := overlapTestGrid(t, []string{
		"A.....",
		"......",
		"......",
		"......",
		"......",
		"......",
	})
	targets := map[graph.VertexID]bool{
		"5,0": true, "5,5": true, "0,5": true, "0,1": true,
	}
	walk := []graph.VertexID{
		"0,0", "1,0", "2,0", "3,0", "4,0", "5,0",
		"5,1", "5,2", "5,3", "5,4", "5,5",
		"4,5", "3,5", "2,5", "1,5", "0,5",
		"0,4", "0,3", "0,2", "0,1",
	}
	optimized, err := optimizeOverlapWalk(g, starts[0], targets, walk, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(optimized) >= len(walk) {
		t.Fatalf("route ordering did not shorten the walk: before %d, after %d", len(walk)-1, len(optimized)-1)
	}
	for target := range targets {
		if !walkContains(optimized, target) {
			t.Fatalf("optimized route omitted target %s: %v", target, optimized)
		}
	}
}

func TestRefineOverlapWalksPreservesCoverageAndReturn(t *testing.T) {
	g, starts := overlapTestGrid(t, []string{"A..", "..."})
	for _, closed := range []bool{false, true} {
		walk := []graph.VertexID{"0,0", "1,0", "2,0", "1,0", "0,0", "0,1", "1,1", "2,1"}
		if closed {
			walk = append(walk, "1,1", "0,1", "0,0")
		}
		original := append([]graph.VertexID(nil), walk...)
		problem := Problem{Graph: g, StartPoints: starts, ReturnToStart: closed}
		refined, err := refineOverlapWalks(problem, [][]graph.VertexID{walk})
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(walk, original) {
			t.Fatalf("closed=%t: input walk mutated", closed)
		}
		if len(refined[0]) >= len(walk) {
			t.Fatalf("closed=%t: walk not improved: %v", closed, refined[0])
		}
		if err := ValidateSolution(problem, buildSolution(problem, refined, assignmentCosts(refined))); err != nil {
			t.Fatalf("closed=%t: %v", closed, err)
		}
		for _, v := range walk {
			if !walkContains(refined[0], v) {
				t.Fatalf("closed=%t: original vertex %s is missing", closed, v)
			}
		}
	}
}

func TestRefineOverlapWalksKeepsBetterExistingRoute(t *testing.T) {
	g, starts := overlapTestGrid(t, []string{"A...."})
	walk := []graph.VertexID{"0,0", "1,0", "2,0", "3,0", "4,0"}
	refined, err := refineOverlapWalks(Problem{Graph: g, StartPoints: starts}, [][]graph.VertexID{walk})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(refined[0], walk) {
		t.Fatalf("optimal route changed: %v", refined[0])
	}
}

func TestOverlapObjectiveIncludesReturnAndBreaksTiesByTotal(t *testing.T) {
	walk := func(cost int) []graph.VertexID { return make([]graph.VertexID, cost+1) }
	if !assignmentBetter([][]graph.VertexID{walk(4), walk(4)}, [][]graph.VertexID{walk(5), walk(1)}) {
		t.Fatal("smaller maximum must win even with larger total")
	}
	if !assignmentBetter([][]graph.VertexID{walk(5), walk(2)}, [][]graph.VertexID{walk(5), walk(3)}) {
		t.Fatal("smaller total must break a maximum tie")
	}
	g, starts := overlapTestGrid(t, []string{"A...."})
	for _, closed := range []bool{false, true} {
		solution, err := (OverlapOptimizer{}).Solve(Problem{Graph: g, StartPoints: starts, ReturnToStart: closed})
		if err != nil {
			t.Fatal(err)
		}
		want := 4
		if closed {
			want = 8
		}
		if solution.Metrics.Makespan != want || solution.Metrics.TotalLength != want {
			t.Fatalf("closed=%t: metrics %+v, want length %d", closed, solution.Metrics, want)
		}
	}
}

func TestOverlapTieBreakPreservesPrimaryObjectives(t *testing.T) {
	disjoint := [][]graph.VertexID{{"a", "b", "c"}, {"d", "e", "f"}}
	overlapping := [][]graph.VertexID{{"a", "b", "c"}, {"d", "b", "f"}}
	if !overlapBetter(disjoint, overlapping) || overlapBetter(overlapping, disjoint) {
		t.Fatal("equal-cost solutions should prefer fewer shared cells")
	}
	longerDisjoint := [][]graph.VertexID{{"a", "b", "c", "g"}, {"d", "e", "f"}}
	if !overlapBetter(overlapping, longerDisjoint) {
		t.Fatal("less overlap must not take priority over makespan")
	}
	largerTotal := [][]graph.VertexID{{"a", "b", "c"}, {"d", "e", "f"}}
	smallerTotal := [][]graph.VertexID{{"a", "b", "c"}, {"d", "b"}}
	if !overlapBetter(smallerTotal, largerTotal) {
		t.Fatal("less overlap must not take priority over total length")
	}
	if got := overlapCount([][]graph.VertexID{{"a", "a", "b"}, {"a", "a", "c"}}); got != 1 {
		t.Fatalf("repeated visits within one route must not increase overlap: %d", got)
	}
}

func TestOverlapOptimizerParallelRows(t *testing.T) {
	g, starts := overlapTestGrid(t, []string{"A.........", "B........."})
	for _, closed := range []bool{false, true} {
		problem := Problem{Graph: g, StartPoints: starts, ReturnToStart: closed, Seed: 42}
		solution, err := (OverlapOptimizer{MaxIterations: 100, TimeLimit: 30 * time.Second}).Solve(problem)
		if err != nil {
			t.Fatal(err)
		}
		if err := ValidateSolution(problem, solution); err != nil {
			t.Fatal(err)
		}
		walks := make([][]graph.VertexID, len(solution.Routes))
		for i, route := range solution.Routes {
			walks[i] = route.Vertices
		}
		if shared := overlapCount(walks); shared != 0 {
			t.Fatalf("closed=%t: unnecessary overlap on parallel rows: %v", closed, solution.Routes)
		}
		want := 9
		if closed {
			want = 18
		}
		if solution.Metrics.Makespan != want || solution.Metrics.TotalLength != 2*want {
			t.Fatalf("closed=%t: unexpected metrics %+v", closed, solution.Metrics)
		}
	}
}

func TestPruneOverlapWalksRemovesGroupOfRedundantTargets(t *testing.T) {
	g, starts := overlapTestGrid(t, []string{"A....", "B...."})
	targets := []map[graph.VertexID]bool{
		{"0,0": true, "1,0": true, "2,0": true, "3,0": true, "4,0": true},
		{"0,1": true, "1,1": true, "2,1": true, "3,1": true, "4,1": true, "2,0": true, "3,0": true},
	}
	for _, closed := range []bool{false, true} {
		problem := Problem{Graph: g, StartPoints: starts, ReturnToStart: closed}
		walks := make([][]graph.VertexID, len(starts))
		for i := range walks {
			var err error
			walks[i], err = overlapWalk(g, starts[i], targets[i], closed)
			if err != nil {
				t.Fatal(err)
			}
		}
		before := assignmentCosts(walks)
		cleaned, err := pruneOverlapWalks(problem, cloneRegions(targets), walks)
		if err != nil {
			t.Fatal(err)
		}
		if err := ValidateSolution(problem, buildSolution(problem, cleaned, assignmentCosts(cleaned))); err != nil {
			t.Fatal(err)
		}
		want := 4
		if closed {
			want = 8
		}
		if got := assignmentCosts(cleaned); got[0] != want || got[1] != want {
			t.Fatalf("closed=%t: costs %v, want [%d %d] (before %v)", closed, got, want, want, before)
		}
		for _, v := range cleaned[1] {
			vertex, _ := g.Vertex(v)
			if vertex.Y != 1 {
				t.Fatalf("closed=%t: redundant overlap remains: %v", closed, cleaned[1])
			}
		}
	}
}

func TestPruneOverlapWalksRemovesOnlyRedundantLoops(t *testing.T) {
	g, starts := overlapTestGrid(t, []string{"A....", "B...."})
	problem := Problem{Graph: g, StartPoints: starts}
	targets := []map[graph.VertexID]bool{
		{"0,0": true, "1,0": true, "2,0": true, "3,0": true, "4,0": true},
		{"0,1": true, "1,1": true, "2,1": true, "3,1": true, "4,1": true},
	}
	walks := [][]graph.VertexID{
		{"0,0", "1,0", "2,0", "3,0", "4,0"},
		{"0,1", "1,1", "2,1", "2,0", "3,0", "2,0", "2,1", "3,1", "4,1"},
	}
	cleaned, err := pruneOverlapWalks(problem, targets, walks)
	if err != nil {
		t.Fatal(err)
	}
	want := []graph.VertexID{"0,1", "1,1", "2,1", "3,1", "4,1"}
	if !reflect.DeepEqual(cleaned[1], want) {
		t.Fatalf("got %v, want %v", cleaned[1], want)
	}
	if err := ValidateSolution(problem, buildSolution(problem, cleaned, assignmentCosts(cleaned))); err != nil {
		t.Fatal(err)
	}

	// A loop reaching the only copy of a cell must remain, including in
	// closed routes where returning to the start is mandatory.
	g, starts = overlapTestGrid(t, []string{"A.."})
	problem = Problem{Graph: g, StartPoints: starts, ReturnToStart: true}
	walks = [][]graph.VertexID{{"0,0", "1,0", "2,0", "1,0", "0,0"}}
	cleaned, err = pruneOverlapWalks(problem, []map[graph.VertexID]bool{{"0,0": true, "1,0": true, "2,0": true}}, walks)
	if err != nil {
		t.Fatal(err)
	}
	if len(cleaned[0]) != 5 {
		t.Fatalf("removed necessary return or coverage: %v", cleaned[0])
	}
}

func TestOverlapOptimizerSharedCorridor(t *testing.T) {
	g, starts := overlapTestGrid(t, []string{
		"..........", "..........", "..........", "..........", "..........", "..........",
		"####.#####", "####.#####", "####.#####", "###...####", "###A#B####",
	})
	for _, closed := range []bool{false, true} {
		t.Run(fmt.Sprint(closed), func(t *testing.T) {
			problem := Problem{Graph: g, StartPoints: starts, ReturnToStart: closed, Seed: 0}
			initial, err := (OverlapOptimizer{MaxIterations: 1, TimeLimit: time.Nanosecond}).Solve(problem)
			if err != nil {
				t.Fatal(err)
			}
			solution, err := (OverlapOptimizer{MaxIterations: 1000, TimeLimit: 30 * time.Second}).Solve(problem)
			if err != nil {
				t.Fatal(err)
			}
			if err := ValidateSolution(problem, solution); err != nil {
				t.Fatal(err)
			}
			for i, route := range solution.Routes {
				for _, v := range []graph.VertexID{"4,6", "4,7", "4,8"} {
					if !walkContains(route.Vertices, v) {
						t.Fatalf("route %d did not use shared corridor %s: %v", i, v, route.Vertices)
					}
				}
				room := 0
				for _, v := range route.Vertices {
					vertex, _ := g.Vertex(v)
					if vertex.Y < 6 {
						room++
					}
				}
				if room == 0 {
					t.Fatalf("route %d did not reach the room", i)
				}
			}
			if solution.Metrics.CoveredVertices != g.VertexCount() || solution.Metrics.CoverageRatio != 1 {
				t.Fatalf("incomplete coverage: %+v", solution.Metrics)
			}
			if solution.Metrics.Makespan >= initial.Metrics.Makespan {
				t.Fatalf("expected LNS to improve initial makespan %d, got %d", initial.Metrics.Makespan, solution.Metrics.Makespan)
			}
		})
	}
}

func TestOverlapOptimizerDeterministicWithFixedIterationBudget(t *testing.T) {
	g, starts := overlapTestGrid(t, []string{"A....", ".....", "....B"})
	problem := Problem{Graph: g, StartPoints: starts, Seed: 42, ReturnToStart: true}
	algorithm := OverlapOptimizer{MaxIterations: 50, TimeLimit: 30 * time.Second}
	first, err := algorithm.Solve(problem)
	if err != nil {
		t.Fatal(err)
	}
	second, err := algorithm.Solve(problem)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("fixed seed produced different solutions: %v and %v", first.Routes, second.Routes)
	}
}

func TestOverlapOptimizerDisconnectedAndInvalidInputs(t *testing.T) {
	g, starts := overlapTestGrid(t, []string{"A..#..B"})
	problem := Problem{Graph: g, StartPoints: starts, ReturnToStart: true}
	solution, err := (OverlapOptimizer{MaxIterations: 20}).Solve(problem)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateSolution(problem, solution); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []Problem{
		{Graph: g, StartPoints: starts[:1]},
		{Graph: g, StartPoints: []graph.VertexID{starts[0], starts[0]}},
		{Graph: g},
	} {
		if _, err := (OverlapOptimizer{}).Solve(invalid); err == nil {
			t.Fatalf("expected error for %+v", invalid)
		}
	}
}

func TestOverlapOptimizerDisableBaselineSkipsDisjointRun(t *testing.T) {
	g, starts := overlapTestGrid(t, []string{
		"..........", "..........", "..........", "..........", "..........", "..........",
		"####.#####", "####.#####", "####.#####", "###...####", "###A#B####",
	})
	for _, closed := range []bool{false, true} {
		problem := Problem{Graph: g, StartPoints: starts, ReturnToStart: closed, Seed: 3}
		pure := &SolveTrace{}
		solution, err := (OverlapOptimizer{MaxIterations: 200, TimeLimit: 30 * time.Second, DisableBaseline: true, Trace: pure}).Solve(problem)
		if err != nil {
			t.Fatal(err)
		}
		if err := ValidateSolution(problem, solution); err != nil {
			t.Fatal(err)
		}
		if pure.Baseline != nil || pure.BaselineSeconds != 0 || pure.BaselineMakespan != 0 || pure.Chosen != "own" {
			t.Fatalf("pure overlap ran or considered the disjoint baseline: %+v", pure)
		}

		hybrid := &SolveTrace{}
		if _, err := (OverlapOptimizer{MaxIterations: 200, TimeLimit: 30 * time.Second, Trace: hybrid}).Solve(problem); err != nil {
			t.Fatal(err)
		}
		if hybrid.Baseline == nil || hybrid.BaselineMakespan == 0 || hybrid.Chosen == "" {
			t.Fatalf("hybrid overlap did not run the disjoint baseline: %+v", hybrid)
		}
	}
}

func TestOverlapOptimizerTraceDoesNotChangeResult(t *testing.T) {
	g, starts := overlapTestGrid(t, []string{"A....", ".....", "....B"})
	problem := Problem{Graph: g, StartPoints: starts, Seed: 7}
	for _, disable := range []bool{false, true} {
		plain, err := (OverlapOptimizer{MaxIterations: 50, TimeLimit: 30 * time.Second, DisableBaseline: disable}).Solve(problem)
		if err != nil {
			t.Fatal(err)
		}
		traced, err := (OverlapOptimizer{MaxIterations: 50, TimeLimit: 30 * time.Second, DisableBaseline: disable, Trace: &SolveTrace{}}).Solve(problem)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(plain, traced) {
			t.Fatalf("trace changed the solution (disable=%v)", disable)
		}
	}
}
