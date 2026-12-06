// Package optimization contains the problem model and coverage algorithms.
package optimization

import "grid-route-optimizer/internal/graph"

// Problem describes the graph and robot starting points to cover.
type Problem struct {
	Graph       *graph.Graph
	StartPoints []graph.VertexID
	// ReturnToStart requires every route to end at its start point.
	ReturnToStart bool
	// Seed initializes the algorithm's random generator; zero is valid.
	Seed int64
}
