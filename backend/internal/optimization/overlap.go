package optimization

import (
	"container/list"
	"fmt"
	"math"
	"math/rand"
	"sort"
	"time"

	"grid-route-optimizer/internal/graph"
)

// OverlapOptimizer searches target assignments and optionally retains the
// disjoint candidate for the hybrid variant.
type OverlapOptimizer struct {
	MaxIterations int
	TimeLimit     time.Duration
	// DisableBaseline turns off the inner disjoint run and its
	// candidate in the final choice, giving a pure overlap variant. The zero
	// value keeps the hybrid behaviour used by the application.
	DisableBaseline bool
	// Trace, when non-nil, receives stage timings; it does not affect Solve.
	Trace *SolveTrace
}

const (
	maxOverlapCachedPathVertices = 250_000
	maxOverlapCachedPathTrees    = 64
)

type overlapPathCacheEntry struct {
	start graph.VertexID
	paths shortestPaths
}

type overlapPathSearch struct {
	neighbors map[graph.VertexID][]graph.VertexID
	pinned    map[graph.VertexID]shortestPaths
	cache     map[graph.VertexID]*list.Element
	uses      map[graph.VertexID]int
	lru       *list.List
	capacity  int

	// Index-based buffers for the early-exit nearest-target search.
	index       map[graph.VertexID]int
	ids         []graph.VertexID
	adjacency   [][]int
	seen        []uint32
	parentIndex []int
	queue       []int
	stamp       uint32

	// Stamped index sets: a vertex i belongs to the current target
	// (candidate) set when targetMark[i] == targetStamp.
	targetMark     []uint32
	targetStamp    uint32
	candidateMark  []uint32
	candidateStamp uint32
	pathBuffer     []int
}

func newOverlapPathSearch(g *graph.Graph, starts []graph.VertexID) *overlapPathSearch {
	vertexCount := g.VertexCount()
	capacity := 1
	if vertexCount > 0 {
		capacity = maxOverlapCachedPathVertices / vertexCount
	}
	if capacity < 1 {
		capacity = 1
	}
	if capacity > maxOverlapCachedPathTrees {
		capacity = maxOverlapCachedPathTrees
	}

	search := &overlapPathSearch{
		neighbors: make(map[graph.VertexID][]graph.VertexID, vertexCount),
		pinned:    make(map[graph.VertexID]shortestPaths, len(starts)),
		cache:     make(map[graph.VertexID]*list.Element, capacity),
		uses:      make(map[graph.VertexID]int),
		lru:       list.New(),
		capacity:  capacity,
	}
	for _, vertex := range g.Vertices() {
		search.neighbors[vertex.ID] = g.Neighbors(vertex.ID)
	}
	for _, start := range starts {
		search.pinned[start] = search.compute(start)
	}
	return search
}

func (s *overlapPathSearch) pathsFrom(start graph.VertexID) shortestPaths {
	if paths, ok := s.cachedPaths(start); ok {
		return paths
	}

	paths := s.compute(start)
	element := s.lru.PushFront(overlapPathCacheEntry{start: start, paths: paths})
	s.cache[start] = element
	if s.lru.Len() > s.capacity {
		oldest := s.lru.Back()
		entry := oldest.Value.(overlapPathCacheEntry)
		delete(s.cache, entry.start)
		s.lru.Remove(oldest)
	}
	return paths
}

func (s *overlapPathSearch) compute(start graph.VertexID) shortestPaths {
	paths := shortestPaths{
		distance: map[graph.VertexID]int{start: 0},
		parent:   make(map[graph.VertexID]graph.VertexID),
		order:    []graph.VertexID{start},
	}
	queue := []graph.VertexID{start}
	for head := 0; head < len(queue); head++ {
		current := queue[head]
		for _, next := range s.neighbors[current] {
			if _, seen := paths.distance[next]; seen {
				continue
			}
			paths.distance[next] = paths.distance[current] + 1
			paths.parent[next] = current
			queue = append(queue, next)
			paths.order = append(paths.order, next)
		}
	}
	return paths
}

// nearestTarget returns the first remaining target in BFS order from start
// together with the parents along the path to it. The early-exit search
// visits vertices in the same order as a full BFS tree, so the result is
// identical to scanning a cached tree, but it touches only the vertices
// closer than the target.
func (s *overlapPathSearch) nearestTarget(start graph.VertexID, remaining map[graph.VertexID]bool) (graph.VertexID, map[graph.VertexID]graph.VertexID, bool) {
	s.ensureIndex()
	source, ok := s.index[start]
	if !ok {
		return "", nil, false
	}
	s.stamp++
	if s.stamp == 0 {
		clear(s.seen)
		s.stamp = 1
	}
	s.seen[source] = s.stamp
	queue := append(s.queue[:0], source)
	found := -1
	for head := 0; head < len(queue) && found < 0; head++ {
		current := queue[head]
		for _, next := range s.adjacency[current] {
			if s.seen[next] == s.stamp {
				continue
			}
			s.seen[next] = s.stamp
			s.parentIndex[next] = current
			queue = append(queue, next)
			if remaining[s.ids[next]] {
				found = next
				break
			}
		}
	}
	s.queue = queue
	if found < 0 {
		return "", nil, false
	}
	parent := make(map[graph.VertexID]graph.VertexID)
	for vertex := found; vertex != source; vertex = s.parentIndex[vertex] {
		parent[s.ids[vertex]] = s.ids[s.parentIndex[vertex]]
	}
	return s.ids[found], parent, true
}

// indexBFS fills distance and parent (both indexed by vertex index) with a
// BFS tree from source, visiting neighbours in the same order as compute.
// Unreachable vertices get distance -1 and parent -1.
func (s *overlapPathSearch) indexBFS(source int, distance, parent []int32) {
	for i := range distance {
		distance[i] = -1
		parent[i] = -1
	}
	distance[source] = 0
	queue := append(s.queue[:0], source)
	for head := 0; head < len(queue); head++ {
		current := queue[head]
		for _, next := range s.adjacency[current] {
			if distance[next] >= 0 {
				continue
			}
			distance[next] = distance[current] + 1
			parent[next] = int32(current)
			queue = append(queue, next)
		}
	}
	s.queue = queue
}

func (s *overlapPathSearch) ensureIndex() {
	if s.index != nil {
		return
	}
	s.index = make(map[graph.VertexID]int, len(s.neighbors))
	for id := range s.neighbors {
		s.ids = append(s.ids, id)
	}
	sort.Slice(s.ids, func(i, j int) bool { return s.ids[i] < s.ids[j] })
	for i, id := range s.ids {
		s.index[id] = i
	}
	s.adjacency = make([][]int, len(s.ids))
	for i, id := range s.ids {
		for _, next := range s.neighbors[id] {
			s.adjacency[i] = append(s.adjacency[i], s.index[next])
		}
	}
	s.seen = make([]uint32, len(s.ids))
	s.parentIndex = make([]int, len(s.ids))
	s.targetMark = make([]uint32, len(s.ids))
	s.candidateMark = make([]uint32, len(s.ids))
}

func nextStamp(mark []uint32, stamp *uint32) uint32 {
	*stamp++
	if *stamp == 0 {
		clear(mark)
		*stamp = 1
	}
	return *stamp
}

// beginSearch starts a new early-exit BFS from source and returns its stamp.
func (s *overlapPathSearch) beginSearch(source int) uint32 {
	stamp := nextStamp(s.seen, &s.stamp)
	s.seen[source] = stamp
	return stamp
}

// nearestMarked is the index form of nearestTarget: it returns the first
// vertex in BFS order from source whose targetMark equals targetStamp (the
// source itself is not tested), or -1. Parents are left in parentIndex.
func (s *overlapPathSearch) nearestMarked(source int) int {
	stamp := s.beginSearch(source)
	mark, want := s.targetMark, s.targetStamp
	queue := append(s.queue[:0], source)
	found := -1
	for head := 0; head < len(queue) && found < 0; head++ {
		current := queue[head]
		for _, next := range s.adjacency[current] {
			if s.seen[next] == stamp {
				continue
			}
			s.seen[next] = stamp
			s.parentIndex[next] = current
			queue = append(queue, next)
			if mark[next] == want {
				found = next
				break
			}
		}
	}
	s.queue = queue
	return found
}

// appendShortestPathIndex appends to walk the BFS shortest path from source
// (excluded) to target (included), identical to following the parents of a
// full BFS tree rooted at source. It reports false when target is unreachable.
func (s *overlapPathSearch) appendShortestPathIndex(walk []graph.VertexID, source, target int) ([]graph.VertexID, bool) {
	if source != target {
		stamp := s.beginSearch(source)
		queue := append(s.queue[:0], source)
		found := false
		for head := 0; head < len(queue) && !found; head++ {
			current := queue[head]
			for _, next := range s.adjacency[current] {
				if s.seen[next] == stamp {
					continue
				}
				s.seen[next] = stamp
				s.parentIndex[next] = current
				queue = append(queue, next)
				if next == target {
					found = true
					break
				}
			}
		}
		s.queue = queue
		if !found {
			return walk, false
		}
	}
	return s.appendParentPath(walk, source, target), true
}

// appendParentPath appends the parentIndex chain from source (excluded) to
// target (included) in forward order.
func (s *overlapPathSearch) appendParentPath(walk []graph.VertexID, source, target int) []graph.VertexID {
	path := s.pathBuffer[:0]
	for vertex := target; vertex != source; vertex = s.parentIndex[vertex] {
		path = append(path, vertex)
	}
	for i := len(path) - 1; i >= 0; i-- {
		walk = append(walk, s.ids[path[i]])
	}
	s.pathBuffer = path
	return walk
}

func (s *overlapPathSearch) cachedPaths(start graph.VertexID) (shortestPaths, bool) {
	if paths, ok := s.pinned[start]; ok {
		return paths, true
	}
	if element, ok := s.cache[start]; ok {
		s.lru.MoveToFront(element)
		return element.Value.(overlapPathCacheEntry).paths, true
	}
	return shortestPaths{}, false
}

func (a OverlapOptimizer) Name() string {
	if a.DisableBaseline {
		return PureOverlapAlgorithm
	}
	return HybridAlgorithm
}

func (a OverlapOptimizer) Solve(problem Problem) (Solution, error) {
	if err := validateProblem(problem); err != nil {
		return Solution{}, err
	}
	g, starts := problem.Graph, problem.StartPoints
	seen := make(map[graph.VertexID]bool, len(starts))
	for _, start := range starts {
		if seen[start] {
			return Solution{}, fmt.Errorf("start point %q is used by more than one agent", start)
		}
		seen[start] = true
	}
	stageStart := time.Now()
	pathSearch := newOverlapPathSearch(g, starts)
	startPaths := make([]shortestPaths, len(starts))
	for i, start := range starts {
		startPaths[i] = pathSearch.pathsFrom(start)
	}
	if reach := reachableFrom(g, starts); len(reach) != g.VertexCount() {
		return Solution{}, fmt.Errorf("%d cell(s) are unreachable from every start point", g.VertexCount()-len(reach))
	}
	initSeconds := secondsSince(stageStart)

	var bestWalks [][]graph.VertexID
	if !a.DisableBaseline {
		stageStart = time.Now()
		var baselineTrace *SolveTrace
		if a.Trace != nil {
			baselineTrace = &SolveTrace{}
			a.Trace.Baseline = baselineTrace
		}
		baseline, err := (DisjointOptimizer{MaxIterations: a.MaxIterations, TimeLimit: a.TimeLimit, Trace: baselineTrace}).Solve(problem)
		if err != nil {
			return Solution{}, fmt.Errorf("disjoint baseline: %w", err)
		}
		bestWalks = make([][]graph.VertexID, len(baseline.Routes))
		for i, route := range baseline.Routes {
			bestWalks[i] = append([]graph.VertexID(nil), route.Vertices...)
		}
		if a.Trace != nil {
			a.Trace.BaselineSeconds = secondsSince(stageStart)
		}
	}

	stageStart = time.Now()
	targets := initialPartition(g, starts)
	walks := make([][]graph.VertexID, len(starts))
	for i := range starts {
		var err error
		walks[i], err = overlapWalkWithSearch(pathSearch, starts[i], targets[i], problem.ReturnToStart)
		if err != nil {
			return Solution{}, fmt.Errorf("initial route %d: %w", i, err)
		}
	}
	topologyTargets, topologyWalks, err := topologySeedAssignment(g, starts, problem.ReturnToStart, pathSearch)
	if err != nil {
		return Solution{}, fmt.Errorf("topology seed: %w", err)
	}
	if topologyWalks != nil && overlapBetter(topologyWalks, walks) {
		targets, walks = topologyTargets, topologyWalks
	}
	if a.Trace != nil {
		a.Trace.InitSeconds = initSeconds + secondsSince(stageStart)
	}
	stageStart = time.Now()
	iterations := a.MaxIterations
	if iterations <= 0 {
		iterations = searchIterationsPerVertex * g.VertexCount()
		if iterations < searchMinIterations {
			iterations = searchMinIterations
		}
		if iterations > searchMaxIterations {
			iterations = searchMaxIterations
		}
	}
	limit := a.TimeLimit
	if limit <= 0 {
		limit = defaultSearchTimeLimit
	}
	deadline := time.Now().Add(limit)
	rng := rand.New(rand.NewSource(problem.Seed))
	it := 0
	for ; it < iterations && len(starts) > 1 && time.Now().Before(deadline); it++ {
		donor := mostLoaded(rng, assignmentCosts(walks))
		cells := sortedCells(g, targets[donor])
		if len(cells) == 0 {
			continue
		}
		// Remove a connected fragment of varying size; the remainder need
		// not stay connected because overlap targets are not regions.
		seed := cells[rng.Intn(len(cells))]
		fragment := []graph.VertexID{seed}
		inFragment := map[graph.VertexID]bool{seed: true}
		size := overlapDestroySize(rng, len(cells))
		for head := 0; head < len(fragment) && len(fragment) < size; head++ {
			neighbors := g.Neighbors(fragment[head])
			rng.Shuffle(len(neighbors), func(i, j int) { neighbors[i], neighbors[j] = neighbors[j], neighbors[i] })
			for _, v := range neighbors {
				if len(fragment) == size {
					break
				}
				if targets[donor][v] && !inFragment[v] {
					inFragment[v] = true
					fragment = append(fragment, v)
				}
			}
		}
		// Copy-on-write: only the donor and the agents receiving fragment
		// targets get private copies; the other target sets are shared.
		candidateTargets := append([]map[graph.VertexID]bool(nil), targets...)
		ownedTargets := make([]bool, len(targets))
		candidateTargets[donor] = copyTargets(targets[donor])
		ownedTargets[donor] = true
		candidateWalks := append([][]graph.VertexID(nil), walks...)
		for _, v := range fragment {
			delete(candidateTargets[donor], v)
		}
		var err error
		candidateWalks[donor], err = overlapWalkWithSearch(pathSearch, starts[donor], candidateTargets[donor], problem.ReturnToStart)
		if err != nil {
			return Solution{}, fmt.Errorf("destroy route %d: %w", donor, err)
		}
		routePlans := make([]*overlapRoutePlan, len(starts))
		for i := range starts {
			routePlans[i] = buildOverlapRoutePlan(pathSearch, starts[i], candidateTargets[i], candidateWalks[i], fragment)
		}
		for fragmentIndex, v := range fragment {
			bestAgent := -1
			var bestWalks [][]graph.VertexID
			for i := range starts {
				if _, reachable := startPaths[i].distance[v]; !reachable {
					continue
				}
				trial := append([][]graph.VertexID(nil), candidateWalks...)
				if !walkContains(trial[i], v) {
					if routePlans[i] != nil {
						trial[i], err = routePlans[i].addTarget(pathSearch, starts[i], candidateTargets[i], trial[i], v, problem.ReturnToStart)
					} else {
						trialTargets := copyTargets(candidateTargets[i])
						trialTargets[v] = true
						trial[i], err = overlapWalkWithSearch(pathSearch, starts[i], trialTargets, problem.ReturnToStart)
					}
					if err != nil {
						return Solution{}, fmt.Errorf("repair route %d: %w", i, err)
					}
				}
				if bestAgent < 0 || overlapBetter(trial, bestWalks) {
					bestAgent, bestWalks = i, trial
				}
			}
			if bestAgent < 0 {
				return Solution{}, fmt.Errorf("no agent can reach target %q", v)
			}
			if !ownedTargets[bestAgent] {
				candidateTargets[bestAgent] = copyTargets(candidateTargets[bestAgent])
				ownedTargets[bestAgent] = true
			}
			candidateTargets[bestAgent][v] = true
			candidateWalks = bestWalks
			routePlans[bestAgent] = buildOverlapRoutePlan(
				pathSearch,
				starts[bestAgent],
				candidateTargets[bestAgent],
				candidateWalks[bestAgent],
				fragment[fragmentIndex+1:],
			)
		}
		if !overlapBetter(walks, candidateWalks) {
			targets, walks = candidateTargets, candidateWalks
		}
	}
	if a.Trace != nil {
		a.Trace.SearchSeconds = secondsSince(stageStart)
		a.Trace.Iterations = it
		a.Trace.IterationLimit = iterations
		a.Trace.StoppedByTime = it < iterations && len(starts) > 1
	}
	stageStart = time.Now()
	// Transfer targets already visited by another walk, but only when
	// rerouting the donor does not worsen the full lexicographic objective.
	for i := range targets {
		for _, v := range sortedCells(g, targets[i]) {
			if !time.Now().Before(deadline) {
				break
			}
			for j := range walks {
				if i == j || !walkContains(walks[j], v) {
					continue
				}
				pruned := copyTargets(targets[i])
				delete(pruned, v)
				route, err := overlapWalkWithSearch(pathSearch, starts[i], pruned, problem.ReturnToStart)
				if err != nil {
					return Solution{}, fmt.Errorf("pruned route %d: %w", i, err)
				}
				trial := append([][]graph.VertexID(nil), walks...)
				trial[i] = route
				if !overlapBetter(walks, trial) {
					targets[i], walks = pruned, trial
					targets[j][v] = true
				}
				break
			}
		}
	}
	walks, err = pruneOverlapWalksWithSearch(problem, targets, walks, pathSearch)
	if err != nil {
		return Solution{}, err
	}
	walks, err = optimizeOverlapWalksWithSearch(g, starts, targets, walks, problem.ReturnToStart, pathSearch)
	if err != nil {
		return Solution{}, fmt.Errorf("route optimization: %w", err)
	}
	solution := buildSolution(problem, walks, assignmentCosts(walks))
	if err := ValidateSolution(problem, solution); err != nil {
		return Solution{}, fmt.Errorf("hybrid produced an invalid solution: %w", err)
	}
	if a.Trace != nil {
		a.Trace.PostSeconds = secondsSince(stageStart)
		a.Trace.OwnMakespan, a.Trace.OwnTotal = summarize(assignmentCosts(walks))
		a.Trace.Chosen = "own"
		if bestWalks != nil {
			a.Trace.BaselineMakespan, a.Trace.BaselineTotal = summarize(assignmentCosts(bestWalks))
		}
	}
	if bestWalks != nil && !overlapBetter(walks, bestWalks) {
		walks = bestWalks
		if a.Trace != nil {
			a.Trace.Chosen = "disjoint"
		}
	}
	stageStart = time.Now()
	walks, err = refineOverlapWalks(problem, walks)
	if err != nil {
		return Solution{}, fmt.Errorf("route refinement: %w", err)
	}
	if a.Trace != nil {
		a.Trace.RefineSeconds = secondsSince(stageStart)
	}
	solution = buildSolution(problem, walks, assignmentCosts(walks))
	if err := ValidateSolution(problem, solution); err != nil {
		return Solution{}, fmt.Errorf("hybrid produced an invalid solution: %w", err)
	}
	return solution, nil
}

func refineOverlapWalks(problem Problem, walks [][]graph.VertexID) ([][]graph.VertexID, error) {
	refined := append([][]graph.VertexID(nil), walks...)
	for i, walk := range refined {
		region := make(map[graph.VertexID]bool, len(walk))
		for _, v := range walk {
			region[v] = true
		}
		if len(region) > 512 {
			continue
		}
		candidate, err := RouteRegion(problem.Graph, region, problem.StartPoints[i], problem.ReturnToStart)
		if err != nil {
			return nil, fmt.Errorf("route %d: %w", i, err)
		}
		trial := append([][]graph.VertexID(nil), refined...)
		trial[i] = candidate
		if overlapBetter(trial, refined) {
			refined = trial
		}
	}
	return refined, nil
}

func overlapDestroySize(rng *rand.Rand, targetCount int) int {
	if targetCount <= 1 {
		return 1
	}
	maxSize := targetCount - 1
	switch rng.Intn(3) {
	case 0:
		if maxSize > 6 {
			maxSize = 6
		}
	case 1:
		size := int(math.Sqrt(float64(targetCount)))
		if size < 6 {
			size = 6
		}
		if maxSize > size {
			maxSize = size
		}
	default:
		size := targetCount / 3
		if size < 6 {
			size = 6
		}
		if maxSize > size {
			maxSize = size
		}
	}
	if maxSize < 1 {
		maxSize = 1
	}
	return 1 + rng.Intn(maxSize)
}

func topologySeedAssignment(g *graph.Graph, starts []graph.VertexID, closed bool, pathSearch *overlapPathSearch) ([]map[graph.VertexID]bool, [][]graph.VertexID, error) {
	// The agent-by-region route matrix is intended for small teams.
	if len(starts) < 2 || len(starts) > 8 {
		return nil, nil, nil
	}
	seeds := farthestPointSeeds(g, len(starts))
	if len(reachableFrom(g, seeds)) != g.VertexCount() {
		return nil, nil, nil
	}
	regions := initialPartition(g, seeds)
	routeOptions := make([][][]graph.VertexID, len(starts))
	for i, start := range starts {
		routeOptions[i] = make([][]graph.VertexID, len(regions))
		for j, region := range regions {
			walk, err := overlapWalkWithSearch(pathSearch, start, region, closed)
			if err != nil {
				return nil, nil, err
			}
			routeOptions[i][j] = walk
		}
	}

	assignment := make([]int, len(starts))
	for i := range assignment {
		assignment[i] = i
	}
	walksFor := func(mapping []int) [][]graph.VertexID {
		walks := make([][]graph.VertexID, len(mapping))
		for agent, region := range mapping {
			walks[agent] = routeOptions[agent][region]
		}
		return walks
	}
	bestWalks := walksFor(assignment)
	for {
		improved := false
		for i := range assignment {
			for j := i + 1; j < len(assignment); j++ {
				assignment[i], assignment[j] = assignment[j], assignment[i]
				candidate := walksFor(assignment)
				if overlapBetter(candidate, bestWalks) {
					bestWalks = candidate
					improved = true
				} else {
					assignment[i], assignment[j] = assignment[j], assignment[i]
				}
			}
		}
		if !improved {
			break
		}
	}

	targets := make([]map[graph.VertexID]bool, len(starts))
	for agent, region := range assignment {
		targets[agent] = regions[region]
	}
	return targets, bestWalks, nil
}

func farthestPointSeeds(g *graph.Graph, count int) []graph.VertexID {
	vertices := g.Vertices()
	if count >= len(vertices) {
		seeds := make([]graph.VertexID, len(vertices))
		for i, vertex := range vertices {
			seeds[i] = vertex.ID
		}
		return seeds
	}

	farthest := func(sources []graph.VertexID) graph.VertexID {
		_, distances := graph.MultiSourceBFS(g, sources)
		best := vertices[0].ID
		for _, vertex := range vertices[1:] {
			if distances[vertex.ID] > distances[best] {
				best = vertex.ID
			}
		}
		return best
	}

	seeds := []graph.VertexID{farthest([]graph.VertexID{vertices[0].ID})}
	for len(seeds) < count {
		seeds = append(seeds, farthest(seeds))
	}
	return seeds
}

func optimizeOverlapWalksWithSearch(g *graph.Graph, starts []graph.VertexID, targets []map[graph.VertexID]bool, walks [][]graph.VertexID, closed bool, pathSearch *overlapPathSearch) ([][]graph.VertexID, error) {
	optimized := make([][]graph.VertexID, len(walks))
	for i, walk := range walks {
		route, err := optimizeOverlapWalkWithSearch(g, starts[i], targets[i], walk, closed, pathSearch)
		if err != nil {
			return nil, fmt.Errorf("route %d: %w", i, err)
		}
		optimized[i] = route
	}
	// Loop pruning may leave a vertex covered only by another walk's transit
	// (targets are not updated there); rebuilding that walk from its targets
	// would drop it, so such walks keep their original route.
	counts := make(map[graph.VertexID]int)
	for _, walk := range optimized {
		for _, v := range walk {
			counts[v]++
		}
	}
	for i, walk := range walks {
		for _, v := range walk {
			if counts[v] > 0 {
				continue
			}
			for _, u := range optimized[i] {
				counts[u]--
			}
			optimized[i] = append([]graph.VertexID(nil), walk...)
			for _, u := range optimized[i] {
				counts[u]++
			}
			break
		}
	}
	return optimized, nil
}

func optimizeOverlapWalk(g *graph.Graph, start graph.VertexID, targets map[graph.VertexID]bool, walk []graph.VertexID, closed bool) ([]graph.VertexID, error) {
	return optimizeOverlapWalkWithSearch(g, start, targets, walk, closed, newOverlapPathSearch(g, []graph.VertexID{start}))
}

func optimizeOverlapWalkWithSearch(g *graph.Graph, start graph.VertexID, targets map[graph.VertexID]bool, walk []graph.VertexID, closed bool, pathSearch *overlapPathSearch) ([]graph.VertexID, error) {
	order := make([]graph.VertexID, 0, len(targets))
	seen := make(map[graph.VertexID]bool, len(targets))
	for _, v := range walk {
		if v != start && targets[v] && !seen[v] {
			order = append(order, v)
			seen[v] = true
		}
	}
	for _, v := range sortedCells(g, targets) {
		if v != start && !seen[v] {
			order = append(order, v)
			seen[v] = true
		}
	}
	if len(order) > 512 {
		return append([]graph.VertexID(nil), walk...), nil
	}

	nodes := append([]graph.VertexID{start}, order...)
	nodeIndex := make(map[graph.VertexID]int, len(nodes))
	for i, node := range nodes {
		nodeIndex[node] = i
	}
	pathSearch.ensureIndex()
	vertexCount := len(pathSearch.ids)
	nodeVertex := make([]int, len(nodes))
	for i, node := range nodes {
		nodeVertex[i] = pathSearch.index[node]
	}
	distances := make([][]int, len(nodes))
	parentRows := make([]int32, len(nodes)*vertexCount)
	distanceRow := make([]int32, vertexCount)
	for i := range nodes {
		parentRow := parentRows[i*vertexCount : (i+1)*vertexCount]
		pathSearch.indexBFS(nodeVertex[i], distanceRow, parentRow)
		row := make([]int, len(nodes))
		for j := range nodes {
			if d := distanceRow[nodeVertex[j]]; d > 0 {
				row[j] = int(d)
			}
		}
		distances[i] = row
	}
	appendPath := func(walk *[]graph.VertexID, target graph.VertexID) error {
		current := (*walk)[len(*walk)-1]
		if current == target {
			return nil
		}
		from := nodeIndex[current]
		parentRow := parentRows[from*vertexCount : (from+1)*vertexCount]
		source, vertex := nodeVertex[from], pathSearch.index[target]
		path := make([]graph.VertexID, 0)
		for vertex != source {
			previous := parentRow[vertex]
			if previous < 0 {
				return fmt.Errorf("target %q unreachable from %q", target, current)
			}
			path = append(path, pathSearch.ids[vertex])
			vertex = int(previous)
		}
		for i := len(path) - 1; i >= 0; i-- {
			*walk = append(*walk, path[i])
		}
		return nil
	}
	distance := func(from, to graph.VertexID) int {
		return distances[nodeIndex[from]][nodeIndex[to]]
	}

	for moves := 0; moves < 100; moves++ {
		improved := false
		for i := 0; i < len(order) && !improved; i++ {
			for j := i + 1; j < len(order); j++ {
				previous := start
				if i > 0 {
					previous = order[i-1]
				}
				oldCost := distance(previous, order[i]) + distance(order[j], previousNext(order, j, start, closed))
				newCost := distance(previous, order[j]) + distance(order[i], previousNext(order, j, start, closed))
				if !closed && j == len(order)-1 {
					oldCost = distance(previous, order[i])
					newCost = distance(previous, order[j])
				}
				if newCost >= oldCost {
					continue
				}
				for left, right := i, j; left < right; left, right = left+1, right-1 {
					order[left], order[right] = order[right], order[left]
				}
				improved = true
				break
			}
		}
		if !improved {
			break
		}
	}

	remaining := copyTargets(targets)
	delete(remaining, start)
	result := []graph.VertexID{start}
	for _, target := range order {
		if !remaining[target] {
			continue
		}
		if err := appendPath(&result, target); err != nil {
			return nil, err
		}
		for _, v := range result {
			delete(remaining, v)
		}
	}
	if len(remaining) > 0 {
		return nil, fmt.Errorf("route order left %d target(s) uncovered", len(remaining))
	}
	if closed && result[len(result)-1] != start {
		if err := appendPath(&result, start); err != nil {
			return nil, err
		}
	}
	return result, nil
}

func previousNext(order []graph.VertexID, index int, start graph.VertexID, closed bool) graph.VertexID {
	if index+1 < len(order) {
		return order[index+1]
	}
	if closed {
		return start
	}
	return order[index]
}

func appendShortestPath(g *graph.Graph, walk *[]graph.VertexID, target graph.VertexID) error {
	current := (*walk)[len(*walk)-1]
	if current == target {
		return nil
	}
	paths := shortestPathsFrom(g, current)
	if _, ok := paths.distance[target]; !ok {
		return fmt.Errorf("target %q unreachable from %q", target, current)
	}
	path := make([]graph.VertexID, 0, paths.distance[target])
	for v := target; v != current; v = paths.parent[v] {
		path = append(path, v)
	}
	for i := len(path) - 1; i >= 0; i-- {
		*walk = append(*walk, path[i])
	}
	return nil
}

func appendShortestPathFromParents(walk *[]graph.VertexID, target graph.VertexID, parents map[graph.VertexID]graph.VertexID) error {
	current := (*walk)[len(*walk)-1]
	if current == target {
		return nil
	}
	path := make([]graph.VertexID, 0)
	for vertex := target; vertex != current; {
		previous, ok := parents[vertex]
		if !ok {
			return fmt.Errorf("target %q unreachable from %q", target, current)
		}
		path = append(path, vertex)
		vertex = previous
	}
	for i := len(path) - 1; i >= 0; i-- {
		*walk = append(*walk, path[i])
	}
	return nil
}

// pruneOverlapWalks removes groups of targets already covered by other
// walks, then removes redundant loops and open-route tails from the walks.
func pruneOverlapWalks(problem Problem, targets []map[graph.VertexID]bool, walks [][]graph.VertexID) ([][]graph.VertexID, error) {
	pathSearch := newOverlapPathSearch(problem.Graph, problem.StartPoints)
	return pruneOverlapWalksWithSearch(problem, targets, walks, pathSearch)
}

func pruneOverlapWalksWithSearch(problem Problem, targets []map[graph.VertexID]bool, walks [][]graph.VertexID, pathSearch *overlapPathSearch) ([][]graph.VertexID, error) {
	for i := range walks {
		covered := make(map[graph.VertexID]int)
		for j, walk := range walks {
			if i != j {
				for _, v := range walk {
					covered[v] = j
				}
			}
		}
		pruned := copyTargets(targets[i])
		changed := false
		for v := range pruned {
			if _, ok := covered[v]; ok {
				delete(pruned, v)
				changed = true
			}
		}
		if !changed {
			continue
		}
		route, err := overlapWalkWithSearch(pathSearch, problem.StartPoints[i], pruned, problem.ReturnToStart)
		if err != nil {
			return nil, fmt.Errorf("pruned route %d: %w", i, err)
		}
		trial := append([][]graph.VertexID(nil), walks...)
		trial[i] = route
		if overlapBetter(trial, walks) {
			for v := range targets[i] {
				if pruned[v] {
					continue
				}
				targets[covered[v]][v] = true
			}
			targets[i] = pruned
			walks = trial
		}
	}

	counts := make(map[graph.VertexID]int)
	for _, walk := range walks {
		for _, v := range walk {
			counts[v]++
		}
	}
	for i, walk := range walks {
		for {
			last := make(map[graph.VertexID]int)
			removed := false
			for end, v := range walk {
				start, exists := last[v]
				last[v] = end
				if !exists {
					continue
				}
				discard := make(map[graph.VertexID]int)
				for _, vertex := range walk[start+1 : end+1] {
					discard[vertex]++
				}
				safe := true
				for vertex, n := range discard {
					if counts[vertex] <= n {
						safe = false
						break
					}
				}
				if !safe {
					continue
				}
				for vertex, n := range discard {
					counts[vertex] -= n
				}
				walk = append(walk[:start+1], walk[end+1:]...)
				removed = true
				break
			}
			if !removed {
				break
			}
		}
		if !problem.ReturnToStart {
			for len(walk) > 1 && counts[walk[len(walk)-1]] > 1 {
				counts[walk[len(walk)-1]]--
				walk = walk[:len(walk)-1]
			}
		}
		walks[i] = walk
	}
	return walks, nil
}

// Route overlap only breaks ties after makespan and total length.
func overlapBetter(a, b [][]graph.VertexID) bool {
	if assignmentBetter(a, b) {
		return true
	}
	if assignmentBetter(b, a) {
		return false
	}
	return overlapCount(a) < overlapCount(b)
}

func overlapCount(walks [][]graph.VertexID) int {
	// lastWalk[v] is 1 + the index of the last walk that visited v, so a
	// single map replaces the per-walk visited sets.
	size := 0
	for _, walk := range walks {
		size += len(walk)
	}
	lastWalk := make(map[graph.VertexID]int, size)
	overlaps := 0
	for w, walk := range walks {
		for _, v := range walk {
			last := lastWalk[v]
			if last == w+1 {
				continue
			}
			if last != 0 {
				overlaps++
			}
			lastWalk[v] = w + 1
		}
	}
	return overlaps
}

func walkContains(walk []graph.VertexID, target graph.VertexID) bool {
	for _, v := range walk {
		if v == target {
			return true
		}
	}
	return false
}

// overlapWalk follows a shortest path to the nearest unvisited target in
// the full graph, counting targets encountered in transit as visited.
func overlapWalk(g *graph.Graph, start graph.VertexID, targets map[graph.VertexID]bool, closed bool) ([]graph.VertexID, error) {
	return overlapWalkWithSearch(newOverlapPathSearch(g, []graph.VertexID{start}), start, targets, closed)
}

type overlapRouteSegment struct {
	startIndex     int
	source         graph.VertexID
	targetRank     int
	hasTarget      bool
	candidateRanks map[graph.VertexID]int
}

type overlapRoutePlan struct {
	segments []overlapRouteSegment
}

// overlapSegmentPaths runs a BFS from source until the first vertex in the
// target set (targetMark), recording the discovery rank of every candidate
// (candidateMark) met on the way. Parents are left in parentIndex.
func (s *overlapPathSearch) overlapSegmentPaths(source int) (int, int, map[graph.VertexID]int) {
	stamp := s.beginSearch(source)
	targetMark, targetStamp := s.targetMark, s.targetStamp
	candidateMark, candidateStamp := s.candidateMark, s.candidateStamp
	candidateRanks := make(map[graph.VertexID]int)
	if candidateMark[source] == candidateStamp {
		candidateRanks[s.ids[source]] = 0
	}
	queue := append(s.queue[:0], source)
	for head := 0; head < len(queue); head++ {
		current := queue[head]
		for _, next := range s.adjacency[current] {
			if s.seen[next] == stamp {
				continue
			}
			s.seen[next] = stamp
			s.parentIndex[next] = current
			queue = append(queue, next)
			rank := len(queue) - 1
			if candidateMark[next] == candidateStamp {
				candidateRanks[s.ids[next]] = rank
			}
			if targetMark[next] == targetStamp {
				s.queue = queue
				return next, rank, candidateRanks
			}
		}
	}
	s.queue = queue
	return -1, 0, candidateRanks
}

// candidateRanksFrom records the BFS discovery rank from source of every
// vertex in the candidate set (candidateMark), stopping once all candidateCount
// candidates have been found.
func (s *overlapPathSearch) candidateRanksFrom(source, candidateCount int) map[graph.VertexID]int {
	ranks := make(map[graph.VertexID]int, candidateCount)
	if candidateCount == 0 {
		return ranks
	}
	stamp := s.beginSearch(source)
	candidateMark, candidateStamp := s.candidateMark, s.candidateStamp
	queue := append(s.queue[:0], source)
	found := 0
	if candidateMark[source] == candidateStamp {
		ranks[s.ids[source]] = 0
		found++
	}
	for head := 0; head < len(queue) && found < candidateCount; head++ {
		for _, next := range s.adjacency[queue[head]] {
			if s.seen[next] == stamp {
				continue
			}
			s.seen[next] = stamp
			queue = append(queue, next)
			if candidateMark[next] == candidateStamp {
				ranks[s.ids[next]] = len(queue) - 1
				found++
			}
		}
	}
	s.queue = queue
	return ranks
}

// segmentMatchesParents reports whether walk[startIndex..endIndex] equals
// the parentIndex chain from source to target.
func (s *overlapPathSearch) segmentMatchesParents(walk []graph.VertexID, startIndex, endIndex, source, target int) bool {
	length := 0
	for vertex := target; vertex != source; vertex = s.parentIndex[vertex] {
		length++
	}
	if length != endIndex-startIndex {
		return false
	}
	position := endIndex
	for vertex := target; ; vertex = s.parentIndex[vertex] {
		if walk[position] != s.ids[vertex] {
			return false
		}
		if vertex == source {
			return true
		}
		position--
	}
}

func buildOverlapRoutePlan(pathSearch *overlapPathSearch, start graph.VertexID, targets map[graph.VertexID]bool, walk, candidates []graph.VertexID) *overlapRoutePlan {
	s := pathSearch
	s.ensureIndex()
	startIndex, startKnown := s.index[start]
	if !startKnown {
		return nil
	}
	targetStamp := nextStamp(s.targetMark, &s.targetStamp)
	remaining := 0
	for v := range targets {
		if v == start {
			continue
		}
		i, ok := s.index[v]
		if !ok {
			return nil
		}
		if s.targetMark[i] != targetStamp {
			s.targetMark[i] = targetStamp
			remaining++
		}
	}
	candidateStamp := nextStamp(s.candidateMark, &s.candidateStamp)
	candidateCount := 0
	for _, candidate := range candidates {
		if i, ok := s.index[candidate]; ok && s.candidateMark[i] != candidateStamp {
			s.candidateMark[i] = candidateStamp
			candidateCount++
		}
	}

	plan := &overlapRoutePlan{}
	current := startIndex
	walkPosition := 0
	for remaining > 0 {
		target, targetRank, candidateRanks := s.overlapSegmentPaths(current)
		if target < 0 {
			return nil
		}
		targetID := s.ids[target]

		end := walkPosition + 1
		for end < len(walk) && walk[end] != targetID {
			end++
		}
		if end == len(walk) || !s.segmentMatchesParents(walk, walkPosition, end, current, target) {
			return nil
		}
		plan.segments = append(plan.segments, overlapRouteSegment{
			startIndex:     walkPosition,
			source:         s.ids[current],
			targetRank:     targetRank,
			hasTarget:      true,
			candidateRanks: candidateRanks,
		})
		for _, vertex := range walk[walkPosition+1 : end+1] {
			if i, ok := s.index[vertex]; ok && s.targetMark[i] == targetStamp {
				s.targetMark[i] = 0
				remaining--
			}
		}
		current = target
		walkPosition = end
	}

	candidateRanks := s.candidateRanksFrom(current, candidateCount)
	plan.segments = append(plan.segments, overlapRouteSegment{
		startIndex:     walkPosition,
		source:         s.ids[current],
		candidateRanks: candidateRanks,
	})
	return plan
}

func (plan *overlapRoutePlan) addTarget(pathSearch *overlapPathSearch, start graph.VertexID, targets map[graph.VertexID]bool, walk []graph.VertexID, added graph.VertexID, closed bool) ([]graph.VertexID, error) {
	for _, segment := range plan.segments {
		rank, reachable := segment.candidateRanks[added]
		if !reachable || (segment.hasTarget && rank >= segment.targetRank) {
			continue
		}

		prefix := append([]graph.VertexID(nil), walk[:segment.startIndex+1]...)
		return appendOverlapSuffixAdding(pathSearch, prefix, segment.source, targets, added, start, closed)
	}

	updatedTargets := copyTargets(targets)
	updatedTargets[added] = true
	return overlapWalkWithSearch(pathSearch, start, updatedTargets, closed)
}

func overlapWalkAddingTarget(pathSearch *overlapPathSearch, start graph.VertexID, targets map[graph.VertexID]bool, walk []graph.VertexID, added graph.VertexID, closed bool) ([]graph.VertexID, error) {
	if walkContains(walk, added) {
		return append([]graph.VertexID(nil), walk...), nil
	}

	remaining := copyTargets(targets)
	delete(remaining, start)
	combined := copyTargets(remaining)
	combined[added] = true
	result := []graph.VertexID{start}
	current := start
	walkPosition := 0

	for len(remaining) > 0 {
		previousTarget, previousParents, hasPreviousTarget := pathSearch.nearestTarget(current, remaining)
		nextTarget, _, hasNextTarget := pathSearch.nearestTarget(current, combined)
		if !hasNextTarget {
			return nil, fmt.Errorf("target %q unreachable from start %q", added, start)
		}
		if !hasPreviousTarget || nextTarget != previousTarget {
			return appendOverlapSuffix(pathSearch, result, current, combined, start, closed)
		}

		end := walkPosition + 1
		for end < len(walk) && walk[end] != previousTarget {
			end++
		}
		if end == len(walk) {
			updatedTargets := copyTargets(targets)
			updatedTargets[added] = true
			return overlapWalkWithSearch(pathSearch, start, updatedTargets, closed)
		}
		if !overlapSegmentMatchesPath(walk, walkPosition, end, current, previousTarget, previousParents) {
			updatedTargets := copyTargets(targets)
			updatedTargets[added] = true
			return overlapWalkWithSearch(pathSearch, start, updatedTargets, closed)
		}
		for _, vertex := range walk[walkPosition+1 : end+1] {
			result = append(result, vertex)
			delete(remaining, vertex)
			delete(combined, vertex)
		}
		current = previousTarget
		walkPosition = end
	}

	return appendOverlapSuffix(pathSearch, result, current, combined, start, closed)
}

func overlapSegmentMatchesPath(walk []graph.VertexID, startIndex, endIndex int, start, target graph.VertexID, parents map[graph.VertexID]graph.VertexID) bool {
	reversed := []graph.VertexID{target}
	for vertex := target; vertex != start; {
		parent, ok := parents[vertex]
		if !ok {
			return false
		}
		vertex = parent
		reversed = append(reversed, vertex)
	}
	if len(reversed) != endIndex-startIndex+1 {
		return false
	}
	for i := range reversed {
		if walk[startIndex+i] != reversed[len(reversed)-1-i] {
			return false
		}
	}
	return true
}

func appendOverlapSuffix(pathSearch *overlapPathSearch, prefix []graph.VertexID, current graph.VertexID, remaining map[graph.VertexID]bool, start graph.VertexID, closed bool) ([]graph.VertexID, error) {
	suffix, err := overlapWalkWithSearch(pathSearch, current, remaining, false)
	if err != nil {
		return nil, err
	}
	result := append(prefix, suffix[1:]...)
	return pathSearch.closeWalk(result, start, closed)
}

// appendOverlapSuffixAdding is appendOverlapSuffix with the remaining
// targets given as (targets ∪ {added}) \ prefix, without building that map.
func appendOverlapSuffixAdding(pathSearch *overlapPathSearch, prefix []graph.VertexID, current graph.VertexID, targets map[graph.VertexID]bool, added, start graph.VertexID, closed bool) ([]graph.VertexID, error) {
	s := pathSearch
	stamp, remaining, ok := s.markTargets(targets, current)
	if ok {
		if i, known := s.index[added]; !known {
			ok = false
		} else if i != s.index[current] && s.targetMark[i] != stamp {
			s.targetMark[i] = stamp
			remaining++
		}
	}
	if !ok {
		return nil, fmt.Errorf("target unreachable from start %q", current)
	}
	for _, vertex := range prefix {
		if i, known := s.index[vertex]; known && s.targetMark[i] == stamp {
			s.targetMark[i] = 0
			remaining--
		}
	}
	var result []graph.VertexID
	found := false
	if currentIndex, known := s.index[current]; known || remaining == 0 {
		result, _, found = s.followMarked(prefix, currentIndex, stamp, remaining)
	}
	if !found {
		return nil, fmt.Errorf("target unreachable from start %q", current)
	}
	return s.closeWalk(result, start, closed)
}

// closeWalk appends the shortest path back to start when closed.
func (s *overlapPathSearch) closeWalk(walk []graph.VertexID, start graph.VertexID, closed bool) ([]graph.VertexID, error) {
	if !closed || walk[len(walk)-1] == start {
		return walk, nil
	}
	last := walk[len(walk)-1]
	lastIndex, lastKnown := s.index[last]
	startIndex, startKnown := s.index[start]
	reachable := false
	if lastKnown && startKnown {
		walk, reachable = s.appendShortestPathIndex(walk, lastIndex, startIndex)
	}
	if !reachable {
		return nil, fmt.Errorf("start %q unreachable from %q", start, last)
	}
	return walk, nil
}

// markTargets loads targets \ {start} into the stamped target set. It
// reports false when a target is not a graph vertex or start is unknown
// while targets remain (both make the walk impossible).
func (s *overlapPathSearch) markTargets(targets map[graph.VertexID]bool, start graph.VertexID) (uint32, int, bool) {
	s.ensureIndex()
	stamp := nextStamp(s.targetMark, &s.targetStamp)
	_, startKnown := s.index[start]
	remaining := 0
	for v := range targets {
		if v == start {
			continue
		}
		i, ok := s.index[v]
		if !ok || !startKnown {
			return stamp, 0, false
		}
		if s.targetMark[i] != stamp {
			s.targetMark[i] = stamp
			remaining++
		}
	}
	return stamp, remaining, true
}

// followMarked extends walk (ending at vertex index current) by repeatedly
// following the BFS shortest path to the nearest marked target, unmarking
// targets passed in transit. It returns the final vertex index.
func (s *overlapPathSearch) followMarked(walk []graph.VertexID, current int, stamp uint32, remaining int) ([]graph.VertexID, int, bool) {
	for remaining > 0 {
		found := s.nearestMarked(current)
		if found < 0 {
			return walk, current, false
		}
		path := s.pathBuffer[:0]
		for vertex := found; vertex != current; vertex = s.parentIndex[vertex] {
			path = append(path, vertex)
		}
		for i := len(path) - 1; i >= 0; i-- {
			vertex := path[i]
			walk = append(walk, s.ids[vertex])
			if s.targetMark[vertex] == stamp {
				s.targetMark[vertex] = 0
				remaining--
			}
		}
		s.pathBuffer = path
		current = found
	}
	return walk, current, true
}

// overlapWalkWithSearch repeatedly follows a BFS shortest path to the
// nearest remaining target, removing targets passed in transit. Target
// membership is kept as a stamped index set, which is equivalent to the
// map-based formulation but avoids hashing in the BFS inner loop.
func overlapWalkWithSearch(pathSearch *overlapPathSearch, start graph.VertexID, targets map[graph.VertexID]bool, closed bool) ([]graph.VertexID, error) {
	s := pathSearch
	stamp, remaining, ok := s.markTargets(targets, start)
	if !ok {
		return nil, fmt.Errorf("target unreachable from start %q", start)
	}
	walk := []graph.VertexID{start}
	walk, _, found := s.followMarked(walk, s.index[start], stamp, remaining)
	if !found {
		return nil, fmt.Errorf("target unreachable from start %q", start)
	}
	return s.closeWalk(walk, start, closed)
}
