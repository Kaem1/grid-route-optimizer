// Command algorithm-tests runs optimizer variants against every test board.
package main

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"

	"grid-route-optimizer/internal/graph"
	"grid-route-optimizer/internal/optimization"
)

func main() {
	if err := run(os.Stdout, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "Blad:", err)
		os.Exit(1)
	}
}

func run(out io.Writer, args []string) error {
	if len(args) > 0 && args[0] == "experiment" {
		return runExperiment(out, args[1:])
	}
	randomSize := 0
	if len(args) != 0 {
		if len(args) != 2 || args[0] != "-random-size" {
			return fmt.Errorf("uzycie: algorithm-tests [-random-size n]")
		}
		var err error
		randomSize, err = strconv.Atoi(args[1])
		if err != nil || randomSize < 2 || randomSize > 300 {
			return fmt.Errorf("rozmiar losowej planszy musi byc liczba z zakresu 2..300")
		}
	}

	boards, err := loadBoards()
	if err != nil {
		return err
	}
	if randomSize > 0 {
		board, err := loadRandomBoard(randomSize)
		if err != nil {
			return err
		}
		boards = append(boards, board)
	}

	writer := csv.NewWriter(out)
	if err := writer.Write([]string{"board", "algorithm", "makespan", "theoretical_minimum", "difference_percent"}); err != nil {
		return err
	}

	algorithms := []optimization.Algorithm{
		optimization.DisjointOptimizer{},
		optimization.OverlapOptimizer{},
	}
	var failures []error
	for _, board := range boards {
		problem := optimization.Problem{Graph: board.graph, StartPoints: board.startPoints}
		minimum := optimization.LowerBoundGlobal(problem)
		if minimum <= 0 {
			failures = append(failures, fmt.Errorf("%s: niepoprawne teoretyczne minimum %d", board.name, minimum))
			continue
		}

		for _, algorithm := range algorithms {
			solution, err := algorithm.Solve(problem)
			if err != nil {
				failures = append(failures, fmt.Errorf("%s/%s: %w", board.name, algorithm.Name(), err))
				continue
			}
			if err := validateSolution(board.graph, board.startPoints, false, solution); err != nil {
				failures = append(failures, fmt.Errorf("%s/%s: niepoprawne rozwiazanie: %w", board.name, algorithm.Name(), err))
				continue
			}

			difference := 100 * float64(solution.Metrics.Makespan-minimum) / float64(minimum)
			if err := writer.Write([]string{
				board.name,
				algorithm.Name(),
				fmt.Sprintf("%d", solution.Metrics.Makespan),
				fmt.Sprintf("%d", minimum),
				fmt.Sprintf("%.2f", difference),
			}); err != nil {
				return err
			}
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return err
	}
	return errors.Join(failures...)
}

func validateSolution(g *graph.Graph, starts []graph.VertexID, returnToStart bool, solution optimization.Solution) error {
	if len(solution.Routes) != len(starts) {
		return fmt.Errorf("liczba tras %d, oczekiwano %d", len(solution.Routes), len(starts))
	}
	visited := make(map[graph.VertexID]bool)
	total, longest := 0, 0
	for i, route := range solution.Routes {
		if len(route.Vertices) == 0 || route.StartPoint != starts[i] || route.Vertices[0] != starts[i] {
			return fmt.Errorf("trasa %d nie zaczyna sie we wlasciwym punkcie", i+1)
		}
		if returnToStart && route.Vertices[len(route.Vertices)-1] != starts[i] {
			return fmt.Errorf("trasa %d nie wraca do startu", i+1)
		}
		if route.Length != len(route.Vertices)-1 {
			return fmt.Errorf("trasa %d ma bledna dlugosc %d", i+1, route.Length)
		}
		for j, v := range route.Vertices {
			if !g.HasVertex(v) || (j > 0 && !g.HasEdge(route.Vertices[j-1], v)) {
				return fmt.Errorf("trasa %d ma niedozwolony krok do %s", i+1, v)
			}
			visited[v] = true
		}
		total += route.Length
		if route.Length > longest {
			longest = route.Length
		}
	}
	if len(visited) != g.VertexCount() {
		return fmt.Errorf("pokryto %d z %d pol", len(visited), g.VertexCount())
	}
	m := solution.Metrics
	if m.NumberOfRoutes != len(starts) || m.TotalLength != total || m.Makespan != longest ||
		m.CoveredVertices != len(visited) || m.CoverageRatio != 1 {
		return fmt.Errorf("metryki nie odpowiadaja trasom: %+v", m)
	}
	return nil
}
