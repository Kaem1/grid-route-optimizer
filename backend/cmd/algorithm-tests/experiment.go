package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"runtime"
	"time"

	"grid-route-optimizer/internal/graph"
	"grid-route-optimizer/internal/grid"
	"grid-route-optimizer/internal/optimization"
	"grid-route-optimizer/internal/routes"
)

type experimentResult struct {
	Board          string                   `json:"board"`
	Size           int                      `json:"size"`
	Seed           int64                    `json:"seed"`
	Return         bool                     `json:"return"`
	Algorithm      string                   `json:"algorithm"`
	Vertices       int                      `json:"vertices"`
	Cols           int                      `json:"cols"`
	Rows           int                      `json:"rows"`
	Obstacles      int                      `json:"obstacles"`
	Walls          int                      `json:"walls"`
	Robots         int                      `json:"robots"`
	Makespan       int                      `json:"makespan"`
	Total          int                      `json:"total_length"`
	Shared         int                      `json:"shared_vertices"`
	LowerBound     int                      `json:"lower_bound"`
	Gap            float64                  `json:"gap"`
	Seconds        float64                  `json:"seconds"`
	TimeLimit      float64                  `json:"time_limit"`
	MaxIterations  int                      `json:"max_iterations"`
	GoVersion      string                   `json:"go_version"`
	Trace          *optimization.SolveTrace `json:"trace,omitempty"`
	StartPoints    []graph.VertexID         `json:"start_points,omitempty"`
	ActiveVertices []graph.VertexID         `json:"active_vertices,omitempty"`
	WallEdges      [][2]graph.VertexID      `json:"wall_edges,omitempty"`
	Routes         [][]graph.VertexID       `json:"routes,omitempty"`
}

// experimentAlgorithm builds one of the three compared variants with an
// optional diagnostic trace. "hybrid" is the hybrid used by the
// application; "overlap" disables its inner disjoint run.
func experimentAlgorithm(name string, limit time.Duration, iterations int, trace *optimization.SolveTrace) (optimization.Algorithm, error) {
	switch optimization.NormalizeAlgorithmName(name) {
	case optimization.DisjointAlgorithm:
		return optimization.DisjointOptimizer{TimeLimit: limit, MaxIterations: iterations, Trace: trace}, nil
	case optimization.HybridAlgorithm:
		return optimization.OverlapOptimizer{TimeLimit: limit, MaxIterations: iterations, Trace: trace}, nil
	case optimization.PureOverlapAlgorithm:
		return optimization.OverlapOptimizer{TimeLimit: limit, MaxIterations: iterations, DisableBaseline: true, Trace: trace}, nil
	}
	return nil, fmt.Errorf("nieznany algorytm %q", name)
}

func runExperiment(out io.Writer, args []string) error {
	flags := flag.NewFlagSet("experiment", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	boardName := flags.String("board", "", "handmade board name")
	size := flags.Int("size", 0, "random board size")
	seed := flags.Int64("seed", 0, "board and algorithm seed")
	closed := flags.Bool("return", false, "return to start")
	algorithmName := flags.String("algorithm", "", "algorithm name")
	timeLimit := flags.Duration("time-limit", 0, "LNS loop time limit (0 = default 2s)")
	maxIterations := flags.Int("max-iterations", 0, "LNS iteration limit (0 = size-dependent default)")
	withRoutes := flags.Bool("routes", false, "include board and routes in the output")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || (*boardName == "") == (*size == 0) {
		return fmt.Errorf("podaj dokladnie jedno z -board i -size")
	}
	var trace *optimization.SolveTrace
	var algorithm optimization.Algorithm
	if *algorithmName != "lower-bound" {
		trace = &optimization.SolveTrace{}
		var err error
		if algorithm, err = experimentAlgorithm(*algorithmName, *timeLimit, *maxIterations, trace); err != nil {
			return err
		}
	}
	var board testBoard
	cols, rows := 0, 0
	if *size != 0 {
		spec, starts, err := grid.GenerateRandomBoardWithSeed(*size, *seed)
		if err != nil {
			return err
		}
		g, err := grid.Build(spec)
		if err != nil {
			return err
		}
		board = testBoard{name: fmt.Sprintf("random-%d", *size), graph: g}
		for _, start := range starts {
			board.startPoints = append(board.startPoints, graph.VertexID(start))
		}
		cols, rows = spec.Cols, spec.Rows
	} else {
		boards, err := loadBoards()
		if err != nil {
			return err
		}
		for _, candidate := range boards {
			if candidate.name == *boardName {
				board = candidate
				break
			}
		}
		if board.graph == nil {
			return fmt.Errorf("nieznana plansza %q", *boardName)
		}
		cols, rows = board.cols, board.rows
	}
	if cols == 0 {
		for _, v := range board.graph.Vertices() {
			if v.X+1 > cols {
				cols = v.X + 1
			}
			if v.Y+1 > rows {
				rows = v.Y + 1
			}
		}
	}
	walls := missingGridEdges(board.graph)
	result := experimentResult{
		Board: board.name, Size: *size, Seed: *seed, Return: *closed,
		Algorithm: *algorithmName, Vertices: board.graph.VertexCount(),
		Cols: cols, Rows: rows, Obstacles: cols*rows - board.graph.VertexCount(), Walls: len(walls),
		Robots: len(board.startPoints), TimeLimit: timeLimit.Seconds(), MaxIterations: *maxIterations,
		GoVersion: runtime.Version(),
	}
	problem := optimization.Problem{
		Graph: board.graph, StartPoints: board.startPoints, ReturnToStart: *closed, Seed: *seed,
	}
	if algorithm == nil {
		started := time.Now()
		result.LowerBound = optimization.LowerBoundGlobal(problem)
		result.Seconds = time.Since(started).Seconds()
		return json.NewEncoder(out).Encode(result)
	}
	started := time.Now()
	solution, err := algorithm.Solve(problem)
	elapsed := time.Since(started).Seconds()
	if err != nil {
		return err
	}
	if err := validateSolution(board.graph, board.startPoints, *closed, solution); err != nil {
		return fmt.Errorf("niepoprawne rozwiazanie: %w", err)
	}
	result.Makespan = solution.Metrics.Makespan
	result.Total = solution.Metrics.TotalLength
	result.Shared = countSharedVertices(solution.Routes)
	result.LowerBound = solution.Metrics.LowerBound
	result.Gap = solution.Metrics.Gap
	result.Seconds = elapsed
	result.Trace = trace
	if *withRoutes {
		result.StartPoints = board.startPoints
		for _, v := range board.graph.Vertices() {
			result.ActiveVertices = append(result.ActiveVertices, v.ID)
		}
		result.WallEdges = walls
		for _, route := range solution.Routes {
			result.Routes = append(result.Routes, route.Vertices)
		}
	}
	return json.NewEncoder(out).Encode(result)
}

// missingGridEdges lists pairs of 4-adjacent active cells without an edge,
// i.e. thin walls between cells.
func missingGridEdges(g *graph.Graph) [][2]graph.VertexID {
	byPos := make(map[[2]int]graph.VertexID)
	for _, v := range g.Vertices() {
		byPos[[2]int{v.X, v.Y}] = v.ID
	}
	var walls [][2]graph.VertexID
	for _, v := range g.Vertices() {
		for _, d := range [][2]int{{1, 0}, {0, 1}} {
			if u, ok := byPos[[2]int{v.X + d[0], v.Y + d[1]}]; ok && !g.HasEdge(v.ID, u) {
				walls = append(walls, [2]graph.VertexID{v.ID, u})
			}
		}
	}
	return walls
}

func countSharedVertices(walks []routes.Route) int {
	visitors := make(map[graph.VertexID]int)
	for _, route := range walks {
		seen := make(map[graph.VertexID]bool)
		for _, v := range route.Vertices {
			seen[v] = true
		}
		for v := range seen {
			visitors[v]++
		}
	}
	shared := 0
	for _, count := range visitors {
		if count > 1 {
			shared++
		}
	}
	return shared
}
