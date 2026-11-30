package optimization

import (
	"fmt"
	"reflect"
	"testing"

	"grid-route-optimizer/internal/graph"
	"grid-route-optimizer/internal/grid"
)

func TestOverlapPathCachePreservesBFSAndRouteOrder(t *testing.T) {
	spec := grid.GridSpec{Cols: 6, Rows: 6}
	for y := 0; y < spec.Rows; y++ {
		for x := 0; x < spec.Cols; x++ {
			spec.ActiveVertices = append(spec.ActiveVertices, grid.VertexID(x, y))
		}
	}
	g, err := grid.Build(spec)
	if err != nil {
		t.Fatal(err)
	}
	starts := []graph.VertexID{"0,0", "5,5"}
	search := newOverlapPathSearch(g, starts)

	for _, vertex := range g.Vertices() {
		got := search.pathsFrom(vertex.ID)
		want := shortestPathsFrom(g, vertex.ID)
		if !reflect.DeepEqual(got.distance, want.distance) || !reflect.DeepEqual(got.parent, want.parent) {
			t.Fatalf("cached BFS differs from regular BFS from %s", vertex.ID)
		}
	}

	routeSearch := newOverlapPathSearch(g, starts)
	targetSets := []map[graph.VertexID]bool{
		{"5,0": true, "0,5": true, "5,5": true},
		{"2,2": true, "3,2": true, "4,4": true},
		{"1,5": true, "4,1": true, "3,3": true},
		{"5,0": true, "2,4": true, "1,1": true},
	}
	for repeat := 0; repeat < 4; repeat++ {
		for _, targets := range targetSets {
			for _, closed := range []bool{false, true} {
				got, err := overlapWalkWithSearch(routeSearch, starts[0], targets, closed)
				if err != nil {
					t.Fatal(err)
				}
				want, err := referenceOverlapWalk(g, starts[0], targets, closed)
				if err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("repeat=%d closed=%t: cached route %v differs from %v", repeat, closed, got, want)
				}
			}
			if len(routeSearch.cache) == 0 {
				t.Fatal("repeated routes did not populate the BFS cache")
			}
		}
	}
}

func TestAddingOneTargetMatchesFullRouteRebuild(t *testing.T) {
	spec := grid.GridSpec{Cols: 6, Rows: 6}
	for y := 0; y < spec.Rows; y++ {
		for x := 0; x < spec.Cols; x++ {
			spec.ActiveVertices = append(spec.ActiveVertices, grid.VertexID(x, y))
		}
	}
	g, err := grid.Build(spec)
	if err != nil {
		t.Fatal(err)
	}
	start := graph.VertexID("0,0")
	search := newOverlapPathSearch(g, []graph.VertexID{start})
	targetSets := []map[graph.VertexID]bool{
		{"5,0": true, "0,5": true, "5,5": true},
		{"2,2": true, "3,2": true, "4,4": true},
		{"1,5": true, "4,1": true, "3,3": true},
	}
	for _, targets := range targetSets {
		for _, closed := range []bool{false, true} {
			base, err := referenceOverlapWalk(g, start, targets, closed)
			if err != nil {
				t.Fatal(err)
			}
			candidates := make([]graph.VertexID, 0, g.VertexCount())
			for _, vertex := range g.Vertices() {
				candidates = append(candidates, vertex.ID)
			}
			plan := buildOverlapRoutePlan(search, start, targets, base, candidates)
			if plan == nil {
				t.Fatalf("canonical route was not reusable: closed=%t", closed)
			}
			for _, vertex := range g.Vertices() {
				added := vertex.ID
				if targets[added] || walkContains(base, added) {
					continue
				}
				withAdded := copyTargets(targets)
				withAdded[added] = true
				want, err := referenceOverlapWalk(g, start, withAdded, closed)
				if err != nil {
					t.Fatal(err)
				}
				got, err := overlapWalkAddingTarget(search, start, targets, base, added, closed)
				if err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("added=%s closed=%t: got %v, want %v", added, closed, got, want)
				}
				got, err = plan.addTarget(search, start, targets, base, added, closed)
				if err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("route plan added=%s closed=%t: got %v, want %v", added, closed, got, want)
				}
			}
		}
	}
}

func TestOverlapRoutePlanFallsBackForNonCanonicalWalk(t *testing.T) {
	spec := grid.GridSpec{Cols: 6, Rows: 6}
	for y := 0; y < spec.Rows; y++ {
		for x := 0; x < spec.Cols; x++ {
			spec.ActiveVertices = append(spec.ActiveVertices, grid.VertexID(x, y))
		}
	}
	g, err := grid.Build(spec)
	if err != nil {
		t.Fatal(err)
	}
	start := graph.VertexID("0,0")
	search := newOverlapPathSearch(g, []graph.VertexID{start})
	targetSets := []map[graph.VertexID]bool{
		{"5,0": true, "0,5": true, "5,5": true},
		{"2,2": true, "3,2": true, "4,4": true},
		{"1,5": true, "4,1": true, "3,3": true},
	}

	for _, targets := range targetSets {
		base, err := referenceOverlapWalk(g, start, targets, false)
		if err != nil {
			t.Fatal(err)
		}
		for _, transit := range base {
			if targets[transit] {
				continue
			}
			withTransit := copyTargets(targets)
			withTransit[transit] = true
			canonical, err := referenceOverlapWalk(g, start, withTransit, false)
			if err != nil {
				t.Fatal(err)
			}
			if reflect.DeepEqual(canonical, base) {
				continue
			}
			candidates := make([]graph.VertexID, 0, g.VertexCount())
			for _, vertex := range g.Vertices() {
				candidates = append(candidates, vertex.ID)
			}
			if plan := buildOverlapRoutePlan(search, start, withTransit, base, candidates); plan != nil {
				t.Fatal("non-canonical walk unexpectedly produced a reusable route plan")
			}
			for _, vertex := range g.Vertices() {
				added := vertex.ID
				if withTransit[added] || walkContains(base, added) {
					continue
				}
				withAdded := copyTargets(withTransit)
				withAdded[added] = true
				want, err := referenceOverlapWalk(g, start, withAdded, false)
				if err != nil {
					t.Fatal(err)
				}
				got, err := overlapWalkWithSearch(search, start, withAdded, false)
				if err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("fallback added=%s: got %v, want %v", added, got, want)
				}
				return
			}
		}
	}
	t.Fatal("test graph did not produce a non-canonical walk after adding a transit target")
}

func referenceOverlapWalk(g *graph.Graph, start graph.VertexID, targets map[graph.VertexID]bool, closed bool) ([]graph.VertexID, error) {
	remaining := copyTargets(targets)
	delete(remaining, start)
	walk := []graph.VertexID{start}
	for len(remaining) > 0 {
		current := walk[len(walk)-1]
		queue := []graph.VertexID{current}
		parent := make(map[graph.VertexID]graph.VertexID)
		seen := map[graph.VertexID]bool{current: true}
		var found graph.VertexID
		foundTarget := false
		for head := 0; head < len(queue) && !foundTarget; head++ {
			for _, next := range g.Neighbors(queue[head]) {
				if seen[next] {
					continue
				}
				seen[next] = true
				parent[next] = queue[head]
				queue = append(queue, next)
				if remaining[next] {
					found, foundTarget = next, true
					break
				}
			}
		}
		if !foundTarget {
			return nil, fmt.Errorf("target unreachable")
		}
		path := []graph.VertexID{}
		for vertex := found; vertex != current; vertex = parent[vertex] {
			path = append(path, vertex)
		}
		for i := len(path) - 1; i >= 0; i-- {
			walk = append(walk, path[i])
			delete(remaining, path[i])
		}
	}
	if closed && walk[len(walk)-1] != start {
		current := walk[len(walk)-1]
		paths := shortestPathsFrom(g, current)
		if _, ok := paths.distance[start]; !ok {
			return nil, fmt.Errorf("target unreachable")
		}
		path := []graph.VertexID{}
		for vertex := start; vertex != current; vertex = paths.parent[vertex] {
			path = append(path, vertex)
		}
		for i := len(path) - 1; i >= 0; i-- {
			walk = append(walk, path[i])
		}
	}
	return walk, nil
}
