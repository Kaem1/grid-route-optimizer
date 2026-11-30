package optimization

import (
	"fmt"
	"math/rand"

	"grid-route-optimizer/internal/graph"
)

// AssignmentLNS separates coverage targets from unrestricted transit paths.
type AssignmentLNS struct{}

func (AssignmentLNS) Name() string { return "assignment-lns" }

const (
	assignmentMaxVertices = 500
	assignmentIterations  = 200
)

type assignmentRouter struct {
	graph *graph.Graph
	paths map[graph.VertexID]shortestPaths
}

func (r *assignmentRouter) from(v graph.VertexID) shortestPaths {
	if paths, ok := r.paths[v]; ok {
		return paths
	}
	paths := shortestPathsFrom(r.graph, v)
	r.paths[v] = paths
	return paths
}

func (r *assignmentRouter) distance(a, b graph.VertexID) (int, bool) {
	d, ok := r.from(a).distance[b]
	return d, ok
}

func (r *assignmentRouter) route(start graph.VertexID, targets map[graph.VertexID]bool, closed bool) ([]graph.VertexID, error) {
	remaining := make(map[graph.VertexID]bool, len(targets))
	for v := range targets {
		if v != start {
			remaining[v] = true
		}
	}
	order := []graph.VertexID{start}
	vertices := r.graph.Vertices()
	for len(remaining) > 0 {
		current := order[len(order)-1]
		paths := r.from(current)
		var next graph.VertexID
		bestDistance, bestDirection := int(^uint(0)>>1), -1
		for _, vertex := range vertices {
			if !remaining[vertex.ID] {
				continue
			}
			d, reachable := paths.distance[vertex.ID]
			if !reachable {
				continue
			}
			direction := 0
			if d == 1 && len(order) > 1 {
				prev, _ := r.graph.Vertex(order[len(order)-2])
				cur, _ := r.graph.Vertex(current)
				if cur.X-prev.X == vertex.X-cur.X && cur.Y-prev.Y == vertex.Y-cur.Y && cur.Z-prev.Z == vertex.Z-cur.Z {
					direction = 1
				}
			}
			if d < bestDistance || (d == bestDistance && direction > bestDirection) {
				bestDistance, bestDirection, next = d, direction, vertex.ID
			}
		}
		if next == "" {
			return nil, fmt.Errorf("target unreachable from start %q", start)
		}
		order = append(order, next)
		delete(remaining, next)
	}

	r.improveOrder(order, closed)
	walk := []graph.VertexID{start}
	if closed && len(order) > 1 {
		order = append(order, start)
	}
	for i := 1; i < len(order); i++ {
		source, target := order[i-1], order[i]
		paths := r.from(source)
		if _, ok := paths.distance[target]; !ok {
			return nil, fmt.Errorf("target %q unreachable from %q", target, source)
		}
		path := []graph.VertexID{}
		for v := target; v != source; v = paths.parent[v] {
			path = append(path, v)
		}
		for j := len(path) - 1; j >= 0; j-- {
			walk = append(walk, path[j])
		}
	}
	return walk, nil
}

func (r *assignmentRouter) improveOrder(order []graph.VertexID, closed bool) {
	// Bounded first-improvement 2-opt, evaluated in the full graph metric.
	for pass := 0; pass < 3; pass++ {
		improved := false
		for i := 1; i < len(order)-1 && !improved; i++ {
			for j := i + 1; j < len(order); j++ {
				oldA, _ := r.distance(order[i-1], order[i])
				newA, _ := r.distance(order[i-1], order[j])
				oldB, newB := 0, 0
				if j+1 < len(order) {
					oldB, _ = r.distance(order[j], order[j+1])
					newB, _ = r.distance(order[i], order[j+1])
				} else if closed {
					oldB, _ = r.distance(order[j], order[0])
					newB, _ = r.distance(order[i], order[0])
				}
				if newA+newB < oldA+oldB {
					for left, right := i, j; left < right; left, right = left+1, right-1 {
						order[left], order[right] = order[right], order[left]
					}
					improved = true
					break
				}
			}
		}
		if !improved {
			break
		}
	}
}

func assignmentCosts(walks [][]graph.VertexID) []int {
	costs := make([]int, len(walks))
	for i, walk := range walks {
		costs[i] = len(walk) - 1
	}
	return costs
}

func assignmentBetter(a, b [][]graph.VertexID) bool {
	aMax, aTotal := summarize(assignmentCosts(a))
	bMax, bTotal := summarize(assignmentCosts(b))
	return aMax < bMax || (aMax == bMax && aTotal < bTotal)
}

func copyTargets(targets map[graph.VertexID]bool) map[graph.VertexID]bool {
	result := make(map[graph.VertexID]bool, len(targets))
	for v := range targets {
		result[v] = true
	}
	return result
}

func (AssignmentLNS) Solve(problem Problem) (Solution, error) {
	if err := validateProblem(problem); err != nil {
		return Solution{}, err
	}
	g := problem.Graph
	if g.VertexCount() > assignmentMaxVertices {
		return Solution{}, fmt.Errorf("assignment-lns supports at most %d vertices; got %d", assignmentMaxVertices, g.VertexCount())
	}
	owner, _ := graph.MultiSourceBFS(g, problem.StartPoints)
	if len(owner) != g.VertexCount() {
		return Solution{}, fmt.Errorf("grid contains a cell unreachable from every start point")
	}
	targets := regionsFromOwner(owner, len(problem.StartPoints))
	router := assignmentRouter{graph: g, paths: make(map[graph.VertexID]shortestPaths)}
	walks := make([][]graph.VertexID, len(targets))
	for i := range targets {
		var err error
		walks[i], err = router.route(problem.StartPoints[i], targets[i], problem.ReturnToStart)
		if err != nil {
			return Solution{}, fmt.Errorf("initial route %d: %w", i, err)
		}
	}

	rng := rand.New(rand.NewSource(problem.Seed))
	for iteration := 0; iteration < assignmentIterations && len(targets) > 1; iteration++ {
		costs := assignmentCosts(walks)
		longest := 0
		for i := 1; i < len(costs); i++ {
			if costs[i] > costs[longest] {
				longest = i
			}
		}
		cells := sortedCells(g, targets[longest])
		if len(cells) == 0 {
			break
		}
		seed := cells[rng.Intn(len(cells))]
		receiver := rng.Intn(len(targets) - 1)
		if receiver >= longest {
			receiver++
		}
		if _, reachable := router.distance(problem.StartPoints[receiver], seed); !reachable {
			continue
		}
		size := 1
		if iteration%2 == 1 {
			size = 3 + rng.Intn(8)
		}
		cluster := map[graph.VertexID]bool{seed: true}
		queue := []graph.VertexID{seed}
		for head := 0; head < len(queue) && len(queue) < size; head++ {
			neighbors := g.Neighbors(queue[head])
			rng.Shuffle(len(neighbors), func(i, j int) { neighbors[i], neighbors[j] = neighbors[j], neighbors[i] })
			for _, v := range neighbors {
				if len(queue) >= size {
					break
				}
				if targets[longest][v] && !cluster[v] {
					cluster[v] = true
					queue = append(queue, v)
				}
			}
		}
		from, to := copyTargets(targets[longest]), copyTargets(targets[receiver])
		for v := range cluster {
			delete(from, v)
			to[v] = true
		}
		fromWalk, err := router.route(problem.StartPoints[longest], from, problem.ReturnToStart)
		if err != nil {
			return Solution{}, fmt.Errorf("reassigned route %d: %w", longest, err)
		}
		toWalk, err := router.route(problem.StartPoints[receiver], to, problem.ReturnToStart)
		if err != nil {
			return Solution{}, fmt.Errorf("reassigned route %d: %w", receiver, err)
		}
		candidate := append([][]graph.VertexID(nil), walks...)
		candidate[longest], candidate[receiver] = fromWalk, toWalk
		if assignmentBetter(candidate, walks) {
			targets[longest], targets[receiver], walks = from, to, candidate
		}
	}

	walks, err := pruneAssignmentTargets(&router, problem, targets, walks)
	if err != nil {
		return Solution{}, err
	}
	return buildSolution(problem, walks, assignmentCosts(walks)), nil
}

func pruneAssignmentTargets(router *assignmentRouter, problem Problem, targets []map[graph.VertexID]bool, walks [][]graph.VertexID) ([][]graph.VertexID, error) {
	// Keep other walks fixed while pruning; accept only if coverage is preserved.
	for i := range targets {
		coveredByOthers := make(map[graph.VertexID]bool)
		for j, walk := range walks {
			if i != j {
				for _, v := range walk {
					coveredByOthers[v] = true
				}
			}
		}
		pruned := copyTargets(targets[i])
		for v := range pruned {
			if coveredByOthers[v] {
				delete(pruned, v)
			}
		}
		route, err := router.route(problem.StartPoints[i], pruned, problem.ReturnToStart)
		if err != nil {
			return nil, fmt.Errorf("pruned route %d: %w", i, err)
		}
		candidate := append([][]graph.VertexID(nil), walks...)
		candidate[i] = route
		covered, _ := coverage(problem.Graph, candidate)
		if covered == problem.Graph.VertexCount() && assignmentBetter(candidate, walks) {
			targets[i], walks = pruned, candidate
		}
	}
	return walks, nil
}
