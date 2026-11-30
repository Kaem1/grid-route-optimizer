package optimization

import (
	"fmt"
	"math/rand"

	"grid-route-optimizer/internal/graph"
)

// TreeLNS is a tree-based large-neighborhood heuristic inspired by BC-mCPP.
// It transfers connected groups between disjoint regions; unlike the paper it
// does not implement its full method or collision avoidance.
type TreeLNS struct{}

func (TreeLNS) Name() string { return "tree-lns" }

func (TreeLNS) Solve(problem Problem) (Solution, error) {
	regions, _, costs, err := weightedVoronoiSearch(problem)
	if err != nil {
		return Solution{}, err
	}
	g := problem.Graph
	rng := rand.New(rand.NewSource(problem.Seed))
	// Each trial destroys a small connected boundary patch and repairs the
	// assignment by transferring it to a neighboring region.
	for iteration := 0; iteration < 120; iteration++ {
		longest := 0
		for i := 1; i < len(costs); i++ {
			if costs[i] > costs[longest] {
				longest = i
			}
		}
		type boundary struct {
			cell graph.VertexID
			to   int
		}
		var candidates []boundary
		for _, v := range sortedCells(g, regions[longest]) {
			if v == problem.StartPoints[longest] {
				continue
			}
			for j, region := range regions {
				if j == longest {
					continue
				}
				for _, neighbor := range g.Neighbors(v) {
					if region[neighbor] {
						candidates = append(candidates, boundary{v, j})
						break
					}
				}
			}
		}
		if len(candidates) == 0 {
			break
		}
		candidate := candidates[rng.Intn(len(candidates))]
		limit := 1 + rng.Intn(10)
		patch := map[graph.VertexID]bool{candidate.cell: true}
		queue := []graph.VertexID{candidate.cell}
		for head := 0; head < len(queue) && len(queue) < limit; head++ {
			neighbors := g.Neighbors(queue[head])
			if len(neighbors) > 1 {
				rng.Shuffle(len(neighbors), func(i, j int) { neighbors[i], neighbors[j] = neighbors[j], neighbors[i] })
			}
			for _, v := range neighbors {
				if len(queue) == limit {
					break
				}
				if regions[longest][v] && !patch[v] && v != problem.StartPoints[longest] {
					patch[v] = true
					queue = append(queue, v)
				}
			}
		}
		from := make(map[graph.VertexID]bool, len(regions[longest]))
		for v := range regions[longest] {
			if !patch[v] {
				from[v] = true
			}
		}
		to := make(map[graph.VertexID]bool, len(regions[candidate.to])+len(patch))
		for v := range regions[candidate.to] {
			to[v] = true
		}
		for v := range patch {
			to[v] = true
		}
		fromWalk, fromErr := WalkRegion(g, from, problem.StartPoints[longest], problem.ReturnToStart)
		if fromErr != nil {
			continue
		}
		toWalk, toErr := WalkRegion(g, to, problem.StartPoints[candidate.to], problem.ReturnToStart)
		if toErr != nil {
			return Solution{}, fmt.Errorf("tree-lns repair: %w", toErr)
		}
		newCosts := append([]int(nil), costs...)
		newCosts[longest], newCosts[candidate.to] = len(fromWalk)-1, len(toWalk)-1
		oldMax, oldTotal := summarize(costs)
		newMax, newTotal := summarize(newCosts)
		if newMax < oldMax || (newMax == oldMax && newTotal < oldTotal) {
			regions[longest], regions[candidate.to], costs = from, to, newCosts
		}
	}
	walks, finalCosts, err := routeAllRegions(g, problem.StartPoints, regions, problem.ReturnToStart)
	if err != nil {
		return Solution{}, err
	}
	return buildSolution(problem, walks, finalCosts), nil
}
