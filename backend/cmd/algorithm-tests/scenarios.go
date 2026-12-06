package main

import (
	"fmt"

	"grid-route-optimizer/internal/graph"
	"grid-route-optimizer/internal/grid"
	"grid-route-optimizer/internal/test_boards"
)

type testBoard struct {
	name        string
	graph       *graph.Graph
	startPoints []graph.VertexID
	cols, rows  int
}

func loadBoards() ([]testBoard, error) {
	loaded, err := test_boards.LoadAll()
	if err != nil {
		return nil, err
	}

	boards := make([]testBoard, 0, len(loaded))
	for _, board := range loaded {
		g, err := grid.Build(board.Grid)
		if err != nil {
			return nil, fmt.Errorf("%s: niepoprawna plansza: %w", board.Name, err)
		}
		startPoints := make([]graph.VertexID, len(board.StartPoints))
		for i, start := range board.StartPoints {
			startPoints[i] = graph.VertexID(start)
		}
		boards = append(boards, testBoard{
			name:        board.Name,
			graph:       g,
			startPoints: startPoints,
			cols:        board.Grid.Cols,
			rows:        board.Grid.Rows,
		})
	}
	return boards, nil
}

func loadRandomBoard(size int) (testBoard, error) {
	spec, startPoints, err := grid.GenerateRandomBoard(size)
	if err != nil {
		return testBoard{}, err
	}
	g, err := grid.Build(spec)
	if err != nil {
		return testBoard{}, fmt.Errorf("niepoprawna losowa plansza: %w", err)
	}
	robotStarts := make([]graph.VertexID, len(startPoints))
	for i, startPoint := range startPoints {
		robotStarts[i] = graph.VertexID(startPoint)
	}
	return testBoard{
		name:        fmt.Sprintf("random-%d", size),
		graph:       g,
		startPoints: robotStarts,
	}, nil
}
