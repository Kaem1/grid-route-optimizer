package graph

// MultiSourceBFS assigns every vertex reachable from sources to whichever
// source discovers it first, using a FIFO queue seeded in source order.
// Neighbors are visited in ascending (Y,X) order, so the result is
// deterministic. Vertices unreachable
// from every source are simply absent from the returned maps.
//
// owner maps a vertex to the index (into sources) of the source that
// discovered it; dist maps it to its graph distance from that source.
// Duplicate entries in sources keep the earliest index.
func MultiSourceBFS(g *Graph, sources []VertexID) (owner map[VertexID]int, dist map[VertexID]int) {
	owner = make(map[VertexID]int, len(sources))
	dist = make(map[VertexID]int, len(sources))

	queue := make([]VertexID, 0, len(sources))
	for i, s := range sources {
		if _, seen := owner[s]; seen {
			continue
		}
		owner[s] = i
		dist[s] = 0
		queue = append(queue, s)
	}

	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]

		for _, n := range g.Neighbors(current) {
			if _, seen := owner[n]; seen {
				continue
			}
			owner[n] = owner[current]
			dist[n] = dist[current] + 1
			queue = append(queue, n)
		}
	}

	return owner, dist
}
