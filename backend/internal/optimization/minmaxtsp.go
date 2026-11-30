package optimization

import (
	"fmt"

	"grid-route-optimizer/internal/graph"
)

// MinMaxTSP uses greedy min-max insertion in the graph's shortest-path metric.
// The expanded walks may share vertices, including transit through other regions.
type MinMaxTSP struct{}

func (MinMaxTSP) Name() string { return "minmax-tsp" }

// The insertion search and distance matrix are cubic and quadratic respectively.
const maxMinMaxTSPVertices = 300

type shortestPaths struct {
	distance map[graph.VertexID]int
	parent   map[graph.VertexID]graph.VertexID
	order    []graph.VertexID
}

func shortestPathsFrom(g *graph.Graph, start graph.VertexID) shortestPaths {
	result := shortestPaths{
		distance: map[graph.VertexID]int{start: 0},
		parent:   make(map[graph.VertexID]graph.VertexID),
	}
	queue := []graph.VertexID{start}
	for head := 0; head < len(queue); head++ {
		current := queue[head]
		for _, next := range g.Neighbors(current) {
			if _, seen := result.distance[next]; seen {
				continue
			}
			result.distance[next] = result.distance[current] + 1
			result.parent[next] = current
			queue = append(queue, next)
		}
	}
	return result
}

func (MinMaxTSP) Solve(problem Problem) (Solution, error) {
	if err := validateProblem(problem); err != nil {
		return Solution{}, err
	}
	g := problem.Graph
	if g.VertexCount() > maxMinMaxTSPVertices {
		return Solution{}, fmt.Errorf("minmax-tsp supports at most %d vertices; got %d", maxMinMaxTSPVertices, g.VertexCount())
	}
	paths := make(map[graph.VertexID]shortestPaths, g.VertexCount())
	for _, vertex := range g.Vertices() {
		paths[vertex.ID] = shortestPathsFrom(g, vertex.ID)
	}
	tours := make([][]graph.VertexID, len(problem.StartPoints))
	costs := make([]int, len(tours))
	assigned := make(map[graph.VertexID]bool, len(tours))
	for i, start := range problem.StartPoints {
		tours[i] = []graph.VertexID{start}
		assigned[start] = true
	}

	for len(assigned) < g.VertexCount() {
		bestRobot, bestPos, bestCost := -1, 0, 0
		bestMax, bestTotal := int(^uint(0)>>1), int(^uint(0)>>1)
		var bestVertex graph.VertexID
		for _, vertex := range g.Vertices() {
			if assigned[vertex.ID] {
				continue
			}
			for robot, tour := range tours {
				if _, ok := paths[tour[0]].distance[vertex.ID]; !ok {
					continue
				}
				for pos := 1; pos <= len(tour); pos++ {
					before := tour[pos-1]
					added := paths[before].distance[vertex.ID]
					if pos < len(tour) {
						after := tour[pos]
						added += paths[vertex.ID].distance[after] - paths[before].distance[after]
					} else if problem.ReturnToStart {
						start := tour[0]
						added += paths[vertex.ID].distance[start] - paths[before].distance[start]
					}
					newCost := costs[robot] + added
					maxCost, total := 0, 0
					for i, cost := range costs {
						if i == robot {
							cost = newCost
						}
						total += cost
						if cost > maxCost {
							maxCost = cost
						}
					}
					if maxCost < bestMax || (maxCost == bestMax && total < bestTotal) {
						bestMax, bestTotal = maxCost, total
						bestRobot, bestPos, bestCost, bestVertex = robot, pos, newCost, vertex.ID
					}
				}
			}
		}
		if bestRobot < 0 {
			return Solution{}, fmt.Errorf("grid contains a cell unreachable from every start point")
		}
		tour := tours[bestRobot]
		tour = append(tour, "")
		copy(tour[bestPos+1:], tour[bestPos:])
		tour[bestPos] = bestVertex
		tours[bestRobot] = tour
		costs[bestRobot] = bestCost
		assigned[bestVertex] = true
	}

	walks := make([][]graph.VertexID, len(tours))
	for i, tour := range tours {
		walks[i] = []graph.VertexID{tour[0]}
		targets := tour[1:]
		if problem.ReturnToStart && len(tour) > 1 {
			targets = append(append([]graph.VertexID(nil), targets...), tour[0])
		}
		current := tour[0]
		for _, target := range targets {
			path := []graph.VertexID{}
			for v := target; v != current; v = paths[current].parent[v] {
				path = append(path, v)
			}
			for j := len(path) - 1; j >= 0; j-- {
				walks[i] = append(walks[i], path[j])
			}
			current = target
		}
	}
	return buildSolution(problem, walks, costs), nil
}
