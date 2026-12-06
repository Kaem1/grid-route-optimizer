package main

import (
	"testing"
	"time"

	"grid-route-optimizer/internal/optimization"
)

func TestDisjointOptimizerReturnRectangleDoesNotRegressInitialRoute(t *testing.T) {
	boards, err := loadBoards()
	if err != nil {
		t.Fatal(err)
	}

	var board *testBoard
	for i := range boards {
		if boards[i].name == "rectangle" {
			board = &boards[i]
			break
		}
	}
	if board == nil {
		t.Fatal("rectangle board not found")
	}

	problem := optimization.Problem{
		Graph:         board.graph,
		StartPoints:   board.startPoints,
		ReturnToStart: true,
		Seed:          1,
	}
	initial, err := (optimization.DisjointOptimizer{MaxIterations: 1, TimeLimit: time.Nanosecond}).Solve(problem)
	if err != nil {
		t.Fatalf("initial partition: %v", err)
	}
	result, err := (optimization.DisjointOptimizer{MaxIterations: 2000, TimeLimit: 2 * time.Second}).Solve(problem)
	if err != nil {
		t.Fatalf("improved partition: %v", err)
	}
	if result.Metrics.Makespan > initial.Metrics.Makespan ||
		(result.Metrics.Makespan == initial.Metrics.Makespan && result.Metrics.TotalLength > initial.Metrics.TotalLength) {
		t.Fatalf("returned-route objective regressed: initial %d/%d, result %d/%d",
			initial.Metrics.Makespan, initial.Metrics.TotalLength,
			result.Metrics.Makespan, result.Metrics.TotalLength)
	}
}
