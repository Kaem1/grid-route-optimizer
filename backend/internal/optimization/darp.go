package optimization

import (
	"fmt"
	"math"

	"grid-route-optimizer/internal/graph"
)

// DARPArea is a connected, area-balancing weighted Voronoi approximation of
// DARP, rather than a reproduction of DARP's assignment matrix and corrections.
type DARPArea struct{}

func (DARPArea) Name() string { return "darp-area" }

func (DARPArea) Solve(problem Problem) (Solution, error) {
	if err := validateProblem(problem); err != nil {
		return Solution{}, err
	}
	g := problem.Graph
	unique := make(map[graph.VertexID]bool, len(problem.StartPoints))
	for _, start := range problem.StartPoints {
		if unique[start] {
			return Solution{}, fmt.Errorf("darp-area requires distinct start points")
		}
		unique[start] = true
	}
	k := len(problem.StartPoints)
	weights := make([]float64, k)
	var best []map[graph.VertexID]bool
	bestScore := math.MaxFloat64
	stale := 0
	for iteration := 0; iteration < 200; iteration++ {
		owner := weightedVoronoiOwner(g, problem.StartPoints, weights)
		if len(owner) != g.VertexCount() {
			return Solution{}, fmt.Errorf("grid contains a cell unreachable from every start point")
		}
		regions := regionsFromOwner(owner, k)
		mean := float64(g.VertexCount()) / float64(k)
		score := 0.0
		for _, region := range regions {
			delta := float64(len(region)) - mean
			score += delta * delta
		}
		if score < bestScore {
			best, bestScore, stale = regions, score, 0
		} else {
			stale++
		}
		if score == 0 || stale >= 50 {
			break
		}
		eta := 0.25 * math.Pow(0.98, float64(iteration))
		for i, region := range regions {
			weights[i] += eta * (float64(len(region)) - mean)
		}
	}
	walks, costs, err := routeAllRegions(g, problem.StartPoints, best, problem.ReturnToStart)
	if err != nil {
		return Solution{}, err
	}
	return buildSolution(problem, walks, costs), nil
}
