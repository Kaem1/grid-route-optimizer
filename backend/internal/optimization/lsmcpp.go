package optimization

import (
	"fmt"
	"math/rand"
	"time"

	"grid-route-optimizer/internal/graph"
)

// LSMCPP implements stage I of LS-MCPP (Large-Scale Multi-Robot Coverage
// Path Planning on Grids), without the path deconfliction stage: the
// reachable vertices are split into disjoint subsets, each connected with
// its agent's start point, and improved by Large Neighborhood Search
// (destroy + repair). The objective is lexicographic: the longest route
// first, the sum of route lengths second.
type LSMCPP struct {
	// MaxIterations limits the LNS loop; 0 selects a size-dependent default.
	MaxIterations int
	// TimeLimit limits the LNS loop; 0 selects defaultLSMCPPTimeLimit.
	TimeLimit time.Duration
	// Trace, when non-nil, receives stage timings; it does not affect Solve.
	Trace *SolveTrace
}

const (
	defaultLSMCPPTimeLimit = 2 * time.Second
	lsmcppMinIterations    = 500
	lsmcppMaxIterations    = 20000
	lsmcppIterationsPerV   = 20
)

// Name identifies this algorithm for the API/registry.
func (LSMCPP) Name() string { return "ls-mcpp" }

// Solve builds an initial connected partition, improves it with LNS and
// routes the best partition found with RouteRegion.
func (a LSMCPP) Solve(problem Problem) (Solution, error) {
	if err := validateProblem(problem); err != nil {
		return Solution{}, err
	}
	g, starts := problem.Graph, problem.StartPoints

	seenStart := make(map[graph.VertexID]bool, len(starts))
	for _, s := range starts {
		if seenStart[s] {
			return Solution{}, fmt.Errorf("start point %q is used by more than one agent", s)
		}
		seenStart[s] = true
	}
	if reach := reachableFrom(g, starts); len(reach) != g.VertexCount() {
		return Solution{}, fmt.Errorf("%d cell(s) are unreachable from every start point", g.VertexCount()-len(reach))
	}

	stageStart := time.Now()
	regions := initialPartition(g, starts)
	costs := make([]int, len(starts))
	for i, start := range starts {
		cost, err := lsmcppRegionCost(g, regions[i], start, problem.ReturnToStart)
		if err != nil {
			return Solution{}, fmt.Errorf("agent %d: %w", i, err)
		}
		costs[i] = cost
	}
	if a.Trace != nil {
		a.Trace.InitSeconds = secondsSince(stageStart)
	}

	stageStart = time.Now()
	regions = a.improve(problem, regions, costs)
	if a.Trace != nil {
		a.Trace.SearchSeconds = secondsSince(stageStart)
	}

	if err := ValidatePartition(g, starts, regions); err != nil {
		return Solution{}, fmt.Errorf("ls-mcpp produced an invalid partition: %w", err)
	}
	stageStart = time.Now()
	walks, finalCosts, err := routeAllRegions(g, starts, regions, problem.ReturnToStart)
	if err != nil {
		return Solution{}, err
	}
	if a.Trace != nil {
		a.Trace.RefineSeconds = secondsSince(stageStart)
	}
	solution := buildSolution(problem, walks, finalCosts)
	if err := ValidateSolution(problem, solution); err != nil {
		return Solution{}, fmt.Errorf("ls-mcpp produced an invalid solution: %w", err)
	}
	return solution, nil
}

func lsmcppRegionCost(g *graph.Graph, region map[graph.VertexID]bool, start graph.VertexID, returnToStart bool) (int, error) {
	var walk []graph.VertexID
	var err error
	if returnToStart {
		walk, err = RouteRegion(g, region, start, true)
	} else {
		walk, err = WalkRegion(g, region, start, false)
	}
	if err != nil {
		return 0, err
	}
	return len(walk) - 1, nil
}

// ValidatePartition checks that regions are pairwise disjoint, cover every
// vertex reachable from the starts, and that each region contains its
// agent's start and is connected.
func ValidatePartition(g *graph.Graph, starts []graph.VertexID, regions []map[graph.VertexID]bool) error {
	if len(regions) != len(starts) {
		return fmt.Errorf("got %d regions for %d agents", len(regions), len(starts))
	}
	assigned := make(map[graph.VertexID]int)
	for i, region := range regions {
		if !region[starts[i]] {
			return fmt.Errorf("region %d does not contain its start %q", i, starts[i])
		}
		for v := range region {
			if j, dup := assigned[v]; dup {
				return fmt.Errorf("vertex %q assigned to agents %d and %d", v, j, i)
			}
			assigned[v] = i
		}
		seen := map[graph.VertexID]bool{starts[i]: true}
		queue := []graph.VertexID{starts[i]}
		for len(queue) > 0 {
			v := queue[0]
			queue = queue[1:]
			for _, nb := range g.NeighborList(v) {
				if region[nb] && !seen[nb] {
					seen[nb] = true
					queue = append(queue, nb)
				}
			}
		}
		if len(seen) != len(region) {
			return fmt.Errorf("region %d is not connected with its start", i)
		}
	}
	for v := range reachableFrom(g, starts) {
		if _, ok := assigned[v]; !ok {
			return fmt.Errorf("reachable vertex %q is not assigned", v)
		}
	}
	return nil
}

// ValidateSolution checks that every route is a valid walk (each step is an
// edge) beginning at its start point, ends at the start when
// ReturnToStart is set, reports a consistent length, and that together the
// routes cover every vertex reachable from the starts.
func ValidateSolution(problem Problem, solution Solution) error {
	if err := validateProblem(problem); err != nil {
		return err
	}
	g, starts := problem.Graph, problem.StartPoints
	if len(solution.Routes) != len(starts) {
		return fmt.Errorf("got %d routes for %d agents", len(solution.Routes), len(starts))
	}

	covered := make(map[graph.VertexID]bool)
	for i, route := range solution.Routes {
		path := route.Vertices
		if len(path) == 0 || path[0] != starts[i] {
			return fmt.Errorf("route %d does not begin at start %q", i, starts[i])
		}
		for s := 1; s < len(path); s++ {
			if !g.HasEdge(path[s-1], path[s]) {
				return fmt.Errorf("route %d: step %d (%q -> %q) is not an edge", i, s, path[s-1], path[s])
			}
		}
		if problem.ReturnToStart && path[len(path)-1] != starts[i] {
			return fmt.Errorf("route %d does not return to its start", i)
		}
		if route.Length != len(path)-1 {
			return fmt.Errorf("route %d reports length %d, walk has %d steps", i, route.Length, len(path)-1)
		}
		for _, v := range path {
			covered[v] = true
		}
	}
	for v := range reachableFrom(g, starts) {
		if !covered[v] {
			return fmt.Errorf("reachable vertex %q is not covered", v)
		}
	}
	return nil
}

// reachableFrom returns every vertex reachable from any of the starts.
func reachableFrom(g *graph.Graph, starts []graph.VertexID) map[graph.VertexID]bool {
	seen := make(map[graph.VertexID]bool, g.VertexCount())
	queue := make([]graph.VertexID, 0, len(starts))
	for _, s := range starts {
		if !seen[s] {
			seen[s] = true
			queue = append(queue, s)
		}
	}
	for len(queue) > 0 {
		v := queue[0]
		queue = queue[1:]
		for _, nb := range g.NeighborList(v) {
			if !seen[nb] {
				seen[nb] = true
				queue = append(queue, nb)
			}
		}
	}
	return seen
}

// initialPartition grows all regions simultaneously by BFS from the starts;
// each cell is claimed through a neighbor already in the region, so every
// region is connected with its start.
func initialPartition(g *graph.Graph, starts []graph.VertexID) []map[graph.VertexID]bool {
	regions := make([]map[graph.VertexID]bool, len(starts))
	ownerOf := make(map[graph.VertexID]int, g.VertexCount())
	var queue []graph.VertexID
	for i, s := range starts {
		regions[i] = map[graph.VertexID]bool{s: true}
		ownerOf[s] = i
		queue = append(queue, s)
	}
	for len(queue) > 0 {
		v := queue[0]
		queue = queue[1:]
		for _, nb := range g.NeighborList(v) {
			if _, taken := ownerOf[nb]; taken {
				continue
			}
			ownerOf[nb] = ownerOf[v]
			regions[ownerOf[v]][nb] = true
			queue = append(queue, nb)
		}
	}
	return regions
}

// improve runs the LNS loop and returns the best partition found. Every
// iteration destroys a connected fragment of the most loaded agent (the
// rest stays connected with its start), repairs by attaching the fragment
// cells to adjacent agents, and keeps the result if it is not worse in
// (makespan, total).
func (a LSMCPP) improve(problem Problem, initial []map[graph.VertexID]bool, initCosts []int) []map[graph.VertexID]bool {
	g, starts := problem.Graph, problem.StartPoints
	if len(starts) < 2 {
		return initial
	}

	iterations := a.MaxIterations
	if iterations <= 0 {
		iterations = lsmcppIterationsPerV * g.VertexCount()
		if iterations < lsmcppMinIterations {
			iterations = lsmcppMinIterations
		}
		if iterations > lsmcppMaxIterations {
			iterations = lsmcppMaxIterations
		}
	}
	limit := a.TimeLimit
	if limit <= 0 {
		limit = defaultLSMCPPTimeLimit
	}
	deadline := time.Now().Add(limit)

	regions := cloneRegions(initial)
	costs := append([]int(nil), initCosts...)
	owner := make(map[graph.VertexID]int, g.VertexCount())
	for i, region := range regions {
		for v := range region {
			owner[v] = i
		}
	}

	curMax, curTotal := summarize(costs)
	best := cloneRegions(regions)
	bestMax, bestTotal := curMax, curTotal
	rng := rand.New(rand.NewSource(problem.Seed))

	it := 0
	stoppedByTime := false
	if a.Trace != nil {
		defer func() {
			a.Trace.Iterations = it
			a.Trace.IterationLimit = iterations
			a.Trace.StoppedByTime = stoppedByTime
			a.Trace.SurrogateMakespan = bestMax
		}()
	}
	for ; it < iterations; it++ {
		if it%16 == 0 && time.Now().After(deadline) {
			stoppedByTime = true
			break
		}

		h := mostLoaded(rng, costs)
		fragment := destroyFragment(rng, g, regions[h], starts[h], owner, h)
		if len(fragment) == 0 {
			continue
		}
		target, ok := repairFragment(rng, g, fragment, h, owner, costs)
		if !ok {
			continue
		}

		// Changed regions are built on copies and committed only if accepted.
		changed := map[int]map[graph.VertexID]bool{h: cloneRegions([]map[graph.VertexID]bool{regions[h]})[0]}
		for _, v := range fragment {
			delete(changed[h], v)
		}
		for _, v := range fragment {
			j := target[v]
			if _, ok := changed[j]; !ok {
				changed[j] = cloneRegions([]map[graph.VertexID]bool{regions[j]})[0]
			}
			changed[j][v] = true
		}

		newCosts := append([]int(nil), costs...)
		valid := true
		for i, region := range changed {
			cost, err := lsmcppRegionCost(g, region, starts[i], problem.ReturnToStart)
			if err != nil {
				valid = false
				break
			}
			newCosts[i] = cost
		}
		if !valid {
			continue
		}

		newMax, newTotal := summarize(newCosts)
		if newMax > curMax || (newMax == curMax && newTotal > curTotal) {
			continue
		}

		for i, region := range changed {
			regions[i] = region
			for v := range region {
				owner[v] = i
			}
		}
		costs = newCosts
		curMax, curTotal = newMax, newTotal

		if curMax < bestMax || (curMax == bestMax && curTotal < bestTotal) {
			bestMax, bestTotal = curMax, curTotal
			best = cloneRegions(regions)
		}
	}
	return best
}

// mostLoaded returns the agent with the largest cost, ties broken randomly.
func mostLoaded(rng *rand.Rand, costs []int) int {
	maxCost, _ := extremes(costs)
	var tied []int
	for i, c := range costs {
		if c == maxCost {
			tied = append(tied, i)
		}
	}
	return tied[rng.Intn(len(tied))]
}

// destroyFragment removes a connected fragment from the region of agent h:
// a whole subtree of a randomized BFS tree rooted at the start, so the
// remainder stays connected with the start. Subtrees whose root touches
// another agent are preferred, as only they can be handed over.
func destroyFragment(rng *rand.Rand, g *graph.Graph, region map[graph.VertexID]bool, start graph.VertexID, owner map[graph.VertexID]int, h int) []graph.VertexID {
	if len(region) < 2 {
		return nil
	}

	order := []graph.VertexID{start}
	parent := map[graph.VertexID]graph.VertexID{}
	seen := map[graph.VertexID]bool{start: true}
	for head := 0; head < len(order); head++ {
		nbs := append([]graph.VertexID(nil), g.Neighbors(order[head])...)
		rng.Shuffle(len(nbs), func(x, y int) { nbs[x], nbs[y] = nbs[y], nbs[x] })
		for _, nb := range nbs {
			if region[nb] && !seen[nb] {
				seen[nb] = true
				parent[nb] = order[head]
				order = append(order, nb)
			}
		}
	}

	size := make(map[graph.VertexID]int, len(order))
	for i := len(order) - 1; i > 0; i-- {
		size[order[i]]++
		size[parent[order[i]]] += size[order[i]]
	}

	maxSize := len(region) / 2
	if maxSize < 1 {
		maxSize = 1
	}
	limit := 1 + rng.Intn(maxSize)

	var all, boundary []graph.VertexID
	for _, v := range order[1:] {
		if size[v] > limit {
			continue
		}
		all = append(all, v)
		for _, nb := range g.NeighborList(v) {
			if j, ok := owner[nb]; ok && j != h {
				boundary = append(boundary, v)
				break
			}
		}
	}
	pool := boundary
	if len(pool) == 0 {
		pool = all
	}
	if len(pool) == 0 {
		return nil
	}
	root := pool[rng.Intn(len(pool))]

	in := map[graph.VertexID]bool{root: true}
	fragment := []graph.VertexID{root}
	for _, v := range order {
		if !in[v] && in[parent[v]] {
			in[v] = true
			fragment = append(fragment, v)
		}
	}
	return fragment
}

// repairFragment assigns every fragment cell to an agent whose current
// region (or already re-assigned fragment cells) is adjacent to it, which
// keeps all regions connected. It greedily picks the (cell, agent) pair
// with the lowest estimated cost of the receiving agent, so the makespan
// grows as little as possible; handing a cell back to the donor h is a
// last resort.
func repairFragment(rng *rand.Rand, g *graph.Graph, fragment []graph.VertexID, h int, owner map[graph.VertexID]int, costs []int) (map[graph.VertexID]int, bool) {
	inFragment := make(map[graph.VertexID]bool, len(fragment))
	for _, v := range fragment {
		inFragment[v] = true
	}
	estimate := append([]int(nil), costs...)
	target := make(map[graph.VertexID]int, len(fragment))

	order := append([]graph.VertexID(nil), fragment...)
	rng.Shuffle(len(order), func(x, y int) { order[x], order[y] = order[y], order[x] })

	for len(target) < len(fragment) {
		bestV, bestJ := graph.VertexID(""), -1
		bestDonor, bestCost := true, 0
		for _, v := range order {
			if _, done := target[v]; done {
				continue
			}
			for _, nb := range g.NeighborList(v) {
				j := -1
				if inFragment[nb] {
					if t, done := target[nb]; done {
						j = t
					}
				} else if o, ok := owner[nb]; ok {
					j = o
				}
				if j < 0 {
					continue
				}
				donor := j == h
				if bestJ < 0 || (bestDonor && !donor) || (donor == bestDonor && estimate[j] < bestCost) {
					bestV, bestJ, bestDonor, bestCost = v, j, donor, estimate[j]
				}
			}
		}
		if bestJ < 0 {
			return nil, false
		}
		target[bestV] = bestJ
		estimate[bestJ] += 2
	}
	return target, true
}

func cloneRegions(regions []map[graph.VertexID]bool) []map[graph.VertexID]bool {
	out := make([]map[graph.VertexID]bool, len(regions))
	for i, region := range regions {
		out[i] = make(map[graph.VertexID]bool, len(region))
		for v := range region {
			out[i][v] = true
		}
	}
	return out
}
