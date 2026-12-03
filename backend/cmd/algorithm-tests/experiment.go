package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"time"

	"grid-route-optimizer/internal/graph"
	"grid-route-optimizer/internal/grid"
	"grid-route-optimizer/internal/optimization"
	"grid-route-optimizer/internal/routes"
)

type experimentResult struct {
	Board      string  `json:"board"`
	Size       int     `json:"size"`
	Seed       int64   `json:"seed"`
	Return     bool    `json:"return"`
	Algorithm  string  `json:"algorithm"`
	Vertices   int     `json:"vertices"`
	Robots     int     `json:"robots"`
	Makespan   int     `json:"makespan"`
	Total      int     `json:"total_length"`
	Shared     int     `json:"shared_vertices"`
	LowerBound int     `json:"lower_bound"`
	Gap        float64 `json:"gap"`
	Seconds    float64 `json:"seconds"`
}

func runExperiment(out io.Writer, args []string) error {
	flags := flag.NewFlagSet("experiment", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	boardName := flags.String("board", "", "handmade board name")
	size := flags.Int("size", 0, "random board size")
	seed := flags.Int64("seed", 0, "board and algorithm seed")
	closed := flags.Bool("return", false, "return to start")
	algorithmName := flags.String("algorithm", "", "algorithm name")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || (*boardName == "") == (*size == 0) {
		return fmt.Errorf("podaj dokladnie jedno z -board i -size")
	}
	var algorithm optimization.Algorithm
	switch *algorithmName {
	case "ls-mcpp":
		algorithm = optimization.LSMCPP{}
	case "ls-mcpp-overlap":
		algorithm = optimization.LSMCPPOverlap{}
	case "lower-bound":
	default:
		return fmt.Errorf("nieznany algorytm %q", *algorithmName)
	}
	var board testBoard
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
	}
	problem := optimization.Problem{
		Graph: board.graph, StartPoints: board.startPoints, ReturnToStart: *closed, Seed: *seed,
	}
	if *algorithmName == "lower-bound" {
		started := time.Now()
		lowerBound := optimization.LowerBoundGlobal(problem)
		return json.NewEncoder(out).Encode(experimentResult{
			Board: board.name, Size: *size, Seed: *seed, Return: *closed,
			Algorithm: *algorithmName, Vertices: board.graph.VertexCount(),
			Robots: len(board.startPoints), LowerBound: lowerBound,
			Seconds: time.Since(started).Seconds(),
		})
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
	return json.NewEncoder(out).Encode(experimentResult{
		Board: board.name, Size: *size, Seed: *seed, Return: *closed,
		Algorithm: algorithm.Name(), Vertices: board.graph.VertexCount(),
		Robots: len(board.startPoints), Makespan: solution.Metrics.Makespan,
		Total: solution.Metrics.TotalLength, Shared: countSharedVertices(solution.Routes),
		LowerBound: solution.Metrics.LowerBound, Gap: solution.Metrics.Gap, Seconds: elapsed,
	})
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
