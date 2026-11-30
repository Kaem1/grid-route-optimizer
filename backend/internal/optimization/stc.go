package optimization

import (
	"errors"
	"fmt"
	"sort"

	"grid-route-optimizer/internal/graph"
)

// STCBalancedCuts is a simplified STC cycle-and-cut baseline, not a full
// implementation of MSTC*'s physical constraints and balanced-cut procedure.
type STCBalancedCuts struct{}

func (STCBalancedCuts) Name() string { return "stc-balanced-cuts" }

var ErrUnsupportedSTC = errors.New("stc-balanced-cuts: unsupported board")

type stcBlock struct{ x, y int }

func (STCBalancedCuts) Solve(problem Problem) (Solution, error) {
	if err := validateProblem(problem); err != nil {
		return Solution{}, err
	}
	g := problem.Graph
	blocks := make(map[stcBlock][4]graph.VertexID)
	for _, v := range g.Vertices() {
		if v.Z != 0 || v.X < 0 || v.Y < 0 {
			return Solution{}, fmt.Errorf("%w: requires nonnegative 2D coordinates", ErrUnsupportedSTC)
		}
		key := stcBlock{v.X / 2, v.Y / 2}
		cells := blocks[key]
		index := (v.Y%2)*2 + v.X%2
		cells[index] = v.ID
		blocks[key] = cells
	}
	adj := make(map[graph.VertexID]map[graph.VertexID]bool, g.VertexCount())
	connect := func(a, b graph.VertexID) {
		if adj[a] == nil {
			adj[a] = make(map[graph.VertexID]bool)
		}
		if adj[b] == nil {
			adj[b] = make(map[graph.VertexID]bool)
		}
		adj[a][b], adj[b][a] = true, true
	}
	remove := func(a, b graph.VertexID) {
		delete(adj[a], b)
		delete(adj[b], a)
	}
	for _, cells := range blocks {
		for _, v := range cells {
			if v == "" {
				return Solution{}, fmt.Errorf("%w: requires complete aligned 2x2 blocks", ErrUnsupportedSTC)
			}
		}
		for _, edge := range [][2]int{{0, 1}, {1, 3}, {3, 2}, {2, 0}} {
			a, b := cells[edge[0]], cells[edge[1]]
			if !g.HasEdge(a, b) {
				return Solution{}, fmt.Errorf("%w: requires open edges inside each 2x2 block", ErrUnsupportedSTC)
			}
			connect(a, b)
		}
	}

	rootVertex, _ := g.Vertex(problem.StartPoints[0])
	root := stcBlock{rootVertex.X / 2, rootVertex.Y / 2}
	seen := map[stcBlock]bool{root: true}
	queue := []stcBlock{root}
	directions := []stcBlock{{1, 0}, {0, 1}, {-1, 0}, {0, -1}}
	for head := 0; head < len(queue); head++ {
		key := queue[head]
		current := blocks[key]
		for _, d := range directions {
			nextKey := stcBlock{key.x + d.x, key.y + d.y}
			next, exists := blocks[nextKey]
			if !exists || seen[nextKey] {
				continue
			}
			var a, b, c, e graph.VertexID
			switch d {
			case stcBlock{1, 0}:
				a, b, c, e = current[1], current[3], next[0], next[2]
			case stcBlock{-1, 0}:
				a, b, c, e = current[0], current[2], next[1], next[3]
			case stcBlock{0, 1}:
				a, b, c, e = current[2], current[3], next[0], next[1]
			case stcBlock{0, -1}:
				a, b, c, e = current[0], current[1], next[2], next[3]
			}
			if !g.HasEdge(a, c) || !g.HasEdge(b, e) {
				continue
			}
			remove(a, b)
			remove(c, e)
			connect(a, c)
			connect(b, e)
			seen[nextKey] = true
			queue = append(queue, nextKey)
		}
	}
	if len(seen) != len(blocks) {
		return Solution{}, fmt.Errorf("%w: requires connected 2x2 blocks with two open crossing edges", ErrUnsupportedSTC)
	}
	start := problem.StartPoints[0]
	cycle := []graph.VertexID{start}
	previous, current := graph.VertexID(""), start
	for {
		var next graph.VertexID
		for _, v := range g.Neighbors(current) {
			if adj[current][v] && v != previous {
				next = v
				break
			}
		}
		if next == "" {
			return Solution{}, fmt.Errorf("stc-balanced-cuts: failed to construct cycle")
		}
		if next == start {
			break
		}
		if len(cycle) >= g.VertexCount() {
			return Solution{}, fmt.Errorf("stc-balanced-cuts: invalid cycle")
		}
		cycle = append(cycle, next)
		previous, current = current, next
	}
	if len(cycle) != g.VertexCount() {
		return Solution{}, fmt.Errorf("stc-balanced-cuts: cycle does not cover the graph")
	}
	return cutSTCCycle(problem, cycle)
}

type stcStart struct{ position, robot int }

func cutSTCCycle(problem Problem, cycle []graph.VertexID) (Solution, error) {
	n, k := len(cycle), len(problem.StartPoints)
	positions := make(map[graph.VertexID]int, n)
	for i, v := range cycle {
		positions[v] = i
	}
	starts := make([]stcStart, k)
	used := make(map[graph.VertexID]bool, k)
	for i, v := range problem.StartPoints {
		if used[v] {
			return Solution{}, fmt.Errorf("stc-balanced-cuts requires distinct start points")
		}
		used[v] = true
		starts[i] = stcStart{positions[v], i}
	}
	if k == 1 {
		walk := append([]graph.VertexID(nil), cycle...)
		if problem.ReturnToStart {
			walk = append(walk, cycle[0])
		}
		return buildSolution(problem, [][]graph.VertexID{walk}, []int{len(walk) - 1}), nil
	}
	sort.Slice(starts, func(i, j int) bool { return starts[i].position < starts[j].position })
	cuts := make([]int, k)
	for i := range starts {
		end := n
		if i+1 < k {
			end = starts[i+1].position
		}
		cuts[i] = (starts[i].position + end - 1) / 2
	}
	measure := func(c []int) (int, int) {
		max, total := 0, 0
		for i, s := range starts {
			begin := (c[(i+k-1)%k] + 1) % n
			left := (s.position - begin + n) % n
			right := (c[i] - s.position + n) % n
			cost := left + right
			if problem.ReturnToStart {
				cost *= 2
			} else if left < right {
				cost += left
			} else {
				cost += right
			}
			total += cost
			if cost > max {
				max = cost
			}
		}
		return max, total
	}
	// Move each boundary locally while improving makespan, then total length.
	for {
		improved := false
		for i := range cuts {
			lower := starts[i].position
			upper := n - 1
			if i+1 < k {
				upper = starts[i+1].position - 1
			}
			for _, delta := range []int{-1, 1} {
				next := cuts[i] + delta
				if next < lower || next > upper {
					continue
				}
				oldMax, oldTotal := measure(cuts)
				cuts[i] = next
				newMax, newTotal := measure(cuts)
				if newMax < oldMax || (newMax == oldMax && newTotal < oldTotal) {
					improved = true
				} else {
					cuts[i] -= delta
				}
			}
		}
		if !improved {
			break
		}
	}
	walks := make([][]graph.VertexID, k)
	costs := make([]int, k)
	for i, s := range starts {
		begin := (cuts[(i+k-1)%k] + 1) % n
		left := (s.position - begin + n) % n
		right := (cuts[i] - s.position + n) % n
		direction := -1
		first, second := left, right
		if right < left {
			direction, first, second = 1, right, left
		}
		walk := []graph.VertexID{cycle[s.position]}
		pos := s.position
		step := func(dir, count int) {
			for j := 0; j < count; j++ {
				pos = (pos + dir + n) % n
				walk = append(walk, cycle[pos])
			}
		}
		step(direction, first)
		step(-direction, first+second)
		if problem.ReturnToStart {
			step(direction, second)
		}
		walks[s.robot] = walk
		costs[s.robot] = len(walk) - 1
	}
	return buildSolution(problem, walks, costs), nil
}
