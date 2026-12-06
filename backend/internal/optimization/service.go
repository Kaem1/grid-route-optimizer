package optimization

import (
	"fmt"
	"time"

	"grid-route-optimizer/internal/graph"
	"grid-route-optimizer/internal/grid"
)

// Service validates a grid and start points and runs the selected algorithm.
type Service struct {
	registry *Registry
}

const (
	DisjointAlgorithm    = "disjoint"
	PureOverlapAlgorithm = "overlap"
	HybridAlgorithm      = "hybrid"
)

// NewService builds a Service backed by the given algorithm registry.
func NewService(registry *Registry) *Service {
	return &Service{registry: registry}
}

// AlgorithmNames lists the available user-facing variants.
func (s *Service) AlgorithmNames() []string {
	names := make([]string, 0, 3)
	for _, name := range []string{DisjointAlgorithm, HybridAlgorithm, PureOverlapAlgorithm} {
		if s.SupportsAlgorithm(name) {
			names = append(names, name)
		}
	}
	return names
}

// SupportsAlgorithm checks registered algorithms and compatible legacy names.
func (s *Service) SupportsAlgorithm(name string) bool {
	name = NormalizeAlgorithmName(name)
	if _, ok := s.registry.Get(name); ok {
		return true
	}
	if name == PureOverlapAlgorithm {
		algorithm, ok := s.registry.Get(HybridAlgorithm)
		_, supportsOverlap := algorithm.(OverlapOptimizer)
		return ok && supportsOverlap
	}
	return false
}

// Simulate validates inputs and runs the requested algorithm.
func (s *Service) Simulate(spec grid.GridSpec, startPointIDs []string, algorithmName string, returnToStart bool) (Solution, error) {
	return s.SimulateWithOptions(spec, startPointIDs, algorithmName, returnToStart, 0, 0)
}

// SimulateWithOptions also sets the repeatable random seed and, for LNS
// algorithms, an optional per-run time limit.
func (s *Service) SimulateWithOptions(spec grid.GridSpec, startPointIDs []string, algorithmName string, returnToStart bool, seed int64, timeLimit time.Duration) (Solution, error) {
	algorithmName = NormalizeAlgorithmName(algorithmName)
	if algorithmName == PureOverlapAlgorithm {
		if algorithm, ok := s.registry.Get(PureOverlapAlgorithm); ok {
			return simulateWithAlgorithm(spec, startPointIDs, algorithm, returnToStart, seed, timeLimit)
		}
		algorithm, ok := s.registry.Get(HybridAlgorithm)
		if !ok {
			return Solution{}, fmt.Errorf("unknown algorithm %q", algorithmName)
		}
		overlap, ok := algorithm.(OverlapOptimizer)
		if !ok {
			return Solution{}, fmt.Errorf("algorithm %q does not support pure overlap", algorithmName)
		}
		overlap.DisableBaseline = true
		return simulateWithAlgorithm(spec, startPointIDs, overlap, returnToStart, seed, timeLimit)
	}
	algorithm, ok := s.registry.Get(algorithmName)
	if !ok {
		return Solution{}, fmt.Errorf("unknown algorithm %q", algorithmName)
	}
	return simulateWithAlgorithm(spec, startPointIDs, algorithm, returnToStart, seed, timeLimit)
}

func simulateWithAlgorithm(spec grid.GridSpec, startPointIDs []string, algorithm Algorithm, returnToStart bool, seed int64, timeLimit time.Duration) (Solution, error) {
	switch configured := algorithm.(type) {
	case DisjointOptimizer:
		configured.TimeLimit = timeLimit
		algorithm = configured
	case OverlapOptimizer:
		configured.TimeLimit = timeLimit
		algorithm = configured
	}

	g, err := grid.Build(spec)
	if err != nil {
		return Solution{}, fmt.Errorf("invalid grid: %w", err)
	}

	if len(startPointIDs) == 0 {
		return Solution{}, fmt.Errorf("at least one start point is required")
	}

	startPoints := make([]graph.VertexID, 0, len(startPointIDs))
	for _, id := range startPointIDs {
		vid := graph.VertexID(id)
		if !g.HasVertex(vid) {
			return Solution{}, fmt.Errorf("start point %q is not an active cell", id)
		}
		startPoints = append(startPoints, vid)
	}

	return algorithm.Solve(Problem{Graph: g, StartPoints: startPoints, ReturnToStart: returnToStart, Seed: seed})
}
