package optimization

import "grid-route-optimizer/internal/routes"

// Metrics summarizes solution quality.
type Metrics struct {
	TotalLength     int
	NumberOfRoutes  int
	CoveredVertices int
	CoverageRatio   float64
	// Makespan is the longest single route length (max_i L_i).
	Makespan int
	// LowerBound is a partition-independent bound on the makespan.
	LowerBound int
	// Gap is (Makespan-LowerBound)/LowerBound, 0 when LowerBound <= 0.
	Gap float64
}

// Solution is the result of running an Algorithm on a Problem.
type Solution struct {
	Routes  []routes.Route
	Metrics Metrics
}
