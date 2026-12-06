// Package api contains HTTP handlers and their JSON data types.
package api

// GridDTO mirrors the frontend's BoardSnapshot: which cells are part of the
// board and where the walls are, using "x,y" and "a|b" string formats.
type GridDTO struct {
	Dimensions     int      `json:"dimensions,omitempty"`
	Cols           int      `json:"cols"`
	Rows           int      `json:"rows"`
	Depth          int      `json:"depth,omitempty"`
	ActiveVertices []string `json:"activeVertices"`
	Walls          []string `json:"walls"`
}

// SimulateRequest is the payload sent when the user starts a simulation:
// the board, the chosen algorithm, and the agents' start points.
type SimulateRequest struct {
	Grid          GridDTO  `json:"grid"`
	StartPoints   []string `json:"startPoints"`
	Algorithm     string   `json:"algorithm"`
	ReturnToStart bool     `json:"returnToStart"`
}

// RandomBoardRequest configures a generated board.
type RandomBoardRequest struct {
	Size            int    `json:"size"`
	Cols            int    `json:"cols,omitempty"`
	Rows            int    `json:"rows,omitempty"`
	ObstaclePercent *int   `json:"obstaclePercent,omitempty"`
	RobotCount      *int   `json:"robotCount,omitempty"`
	Seed            *int64 `json:"seed,omitempty"`
}

// RandomBoardResponse contains a generated board and robot start points.
type RandomBoardResponse struct {
	Grid        GridDTO  `json:"grid"`
	StartPoints []string `json:"startPoints"`
}

// RouteDTO is one agent's computed walk.
type RouteDTO struct {
	StartPoint string   `json:"startPoint"`
	Vertices   []string `json:"vertices"`
	Length     int      `json:"length"`
}

// MetricsDTO is the wire form of optimization.Metrics.
type MetricsDTO struct {
	TotalLength     int     `json:"totalLength"`
	NumberOfRoutes  int     `json:"numberOfRoutes"`
	CoveredVertices int     `json:"coveredVertices"`
	CoverageRatio   float64 `json:"coverageRatio"`
	Makespan        int     `json:"makespan"`
	LowerBound      int     `json:"lowerBound"`
	Gap             float64 `json:"gap"`
}

// SimulateResponse is returned once the requested algorithm has finished.
type SimulateResponse struct {
	Algorithm string     `json:"algorithm"`
	Routes    []RouteDTO `json:"routes"`
	Metrics   MetricsDTO `json:"metrics"`
}

// AlgorithmsResponse lists the algorithms the frontend can choose from.
type AlgorithmsResponse struct {
	Algorithms []string `json:"algorithms"`
}

// ErrorResponse is returned for any request that fails validation.
type ErrorResponse struct {
	Error string `json:"error"`
}

// HealthResponse is returned by GET /api/health.
type HealthResponse struct {
	Status string `json:"status"`
}

type TestBoardDTO struct {
	Name        string `json:"name"`
	Cols        int    `json:"cols"`
	Rows        int    `json:"rows"`
	ActiveCells int    `json:"activeCells"`
	RobotCount  int    `json:"robotCount"`
}

type TestBoardsResponse struct {
	Boards []TestBoardDTO `json:"boards"`
}

type RandomBenchmarkConfig struct {
	Cols            int `json:"cols"`
	Rows            int `json:"rows"`
	ObstaclePercent int `json:"obstaclePercent"`
	RobotCount      int `json:"robotCount"`
}

type BenchmarkRequest struct {
	BoardName     string                 `json:"boardName,omitempty"`
	RandomBoard   *RandomBenchmarkConfig `json:"randomBoard,omitempty"`
	Algorithm     string                 `json:"algorithm"`
	SeedStart     int64                  `json:"seedStart"`
	SeedCount     int                    `json:"seedCount"`
	TimeLimitMs   int                    `json:"timeLimitMs"`
	ReturnToStart bool                   `json:"returnToStart"`
}

type BenchmarkResultDTO struct {
	BoardName          string  `json:"boardName"`
	Algorithm          string  `json:"algorithm"`
	SeedCount          int     `json:"seedCount"`
	MakespanMean       float64 `json:"makespanMean"`
	ElapsedSecondsMean float64 `json:"elapsedSecondsMean"`
	GapPercentMean     float64 `json:"gapPercentMean"`
}
