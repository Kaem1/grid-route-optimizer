package optimization

import "grid-route-optimizer/internal/graph"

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
		for _, next := range g.NeighborList(current) {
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
