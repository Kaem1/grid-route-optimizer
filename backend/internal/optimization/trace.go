package optimization

import "time"

// SolveTrace collects optional diagnostics of a single Solve call. It is
// filled only when an algorithm is given a non-nil Trace and never changes
// the search itself.
type SolveTrace struct {
	// BaselineSeconds is the inner disjoint LS-MCPP run of the hybrid
	// overlap variant (zero when that run is disabled).
	BaselineSeconds float64 `json:"baseline_seconds"`
	// InitSeconds covers initial partitions/assignments and their routing.
	InitSeconds float64 `json:"init_seconds"`
	// SearchSeconds is the time spent in the LNS loop.
	SearchSeconds float64 `json:"search_seconds"`
	// PostSeconds covers target transfers, pruning and 2-opt (overlap only).
	PostSeconds float64 `json:"post_seconds"`
	// RefineSeconds is the final RouteRegion routing of each robot.
	RefineSeconds float64 `json:"refine_seconds"`

	Iterations     int  `json:"iterations"`
	IterationLimit int  `json:"iteration_limit"`
	StoppedByTime  bool `json:"stopped_by_time"`

	// SurrogateMakespan is the best LNS objective of the disjoint variant
	// (WalkRegion/RouteRegion cost used inside the search).
	SurrogateMakespan int `json:"surrogate_makespan,omitempty"`

	// Hybrid overlap only: makespans/totals of both final candidates
	// (before the last RouteRegion refinement) and which one was chosen.
	OwnMakespan      int    `json:"own_makespan,omitempty"`
	OwnTotal         int    `json:"own_total,omitempty"`
	BaselineMakespan int    `json:"baseline_makespan,omitempty"`
	BaselineTotal    int    `json:"baseline_total,omitempty"`
	Chosen           string `json:"chosen,omitempty"`

	// Baseline holds the trace of the inner disjoint run, if any.
	Baseline *SolveTrace `json:"baseline,omitempty"`
}

func secondsSince(started time.Time) float64 { return time.Since(started).Seconds() }
