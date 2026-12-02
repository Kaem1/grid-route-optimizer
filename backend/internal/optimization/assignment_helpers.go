package optimization

import "grid-route-optimizer/internal/graph"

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
