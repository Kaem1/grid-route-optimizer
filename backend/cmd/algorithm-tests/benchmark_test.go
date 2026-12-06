package main

import (
	"fmt"
	"testing"

	"grid-route-optimizer/internal/optimization"
)

func BenchmarkCurrentAlgorithms(b *testing.B) {
	boards, err := loadBoards()
	if err != nil {
		b.Fatal(err)
	}
	algorithms := []optimization.Algorithm{
		optimization.DisjointOptimizer{},
		optimization.OverlapOptimizer{},
	}

	for _, board := range boards {
		for _, algorithm := range algorithms {
			b.Run(fmt.Sprintf("%s/%s", board.name, algorithm.Name()), func(b *testing.B) {
				problem := optimization.Problem{Graph: board.graph, StartPoints: board.startPoints}
				var solution optimization.Solution
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					solution, err = algorithm.Solve(problem)
					if err != nil {
						b.Fatal(err)
					}
				}
				b.StopTimer()
				if err := validateSolution(board.graph, board.startPoints, false, solution); err != nil {
					b.Fatal(err)
				}
				b.ReportMetric(float64(solution.Metrics.Makespan), "makespan")
				b.ReportMetric(float64(optimization.LowerBoundGlobal(problem)), "minimum")
			})
		}
	}
}
