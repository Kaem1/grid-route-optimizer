package main

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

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

type boardFile struct {
	Cols           int      `json:"cols"`
	Rows           int      `json:"rows"`
	Depth          int      `json:"depth"`
	Dimensions     int      `json:"dimensions"`
	ActiveVertices []string `json:"activeVertices"`
	Walls          []string `json:"walls"`
	StartPoints    []string `json:"startPoints"`
}

func loadBoards() ([]testBoard, error) {
	entries, err := test_boards.Files.ReadDir(".")
	if err != nil {
		return nil, fmt.Errorf("nie mozna odczytac plansz testowych: %w", err)
	}

	boards := make([]testBoard, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".txt") {
			continue
		}
		board, err := loadBoard(entry)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", entry.Name(), err)
		}
		boards = append(boards, board)
	}
	if len(boards) == 0 {
		return nil, fmt.Errorf("brak plansz .txt w internal/test_boards")
	}
	return boards, nil
}

func loadBoard(entry fs.DirEntry) (testBoard, error) {
	data, err := test_boards.Files.ReadFile(entry.Name())
	if err != nil {
		return testBoard{}, fmt.Errorf("nie mozna odczytac pliku: %w", err)
	}
	data = unwrapBoardJSON(data)
	var file boardFile
	if err := json.Unmarshal(data, &file); err != nil {
		return testBoard{}, fmt.Errorf("niepoprawny JSON: %w", err)
	}
	spec := grid.GridSpec{
		Dimensions:     file.Dimensions,
		Cols:           file.Cols,
		Rows:           file.Rows,
		Depth:          file.Depth,
		ActiveVertices: file.ActiveVertices,
		Walls:          file.Walls,
	}
	g, err := grid.Build(spec)
	if err != nil {
		return testBoard{}, fmt.Errorf("niepoprawna plansza: %w", err)
	}
	if len(file.StartPoints) == 0 {
		return testBoard{}, fmt.Errorf("brak punktow startowych")
	}
	startPoints := make([]graph.VertexID, len(file.StartPoints))
	seen := make(map[graph.VertexID]bool, len(startPoints))
	for i, start := range file.StartPoints {
		id := graph.VertexID(start)
		if !g.HasVertex(id) {
			return testBoard{}, fmt.Errorf("punkt startowy %q nie jest aktywnym polem", start)
		}
		if seen[id] {
			return testBoard{}, fmt.Errorf("powtorzony punkt startowy %q", start)
		}
		seen[id] = true
		startPoints[i] = id
	}
	return testBoard{
		name:        strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name())),
		graph:       g,
		startPoints: startPoints,
		cols:        file.Cols,
		rows:        file.Rows,
	}, nil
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

func unwrapBoardJSON(data []byte) []byte {
	text := strings.TrimSpace(string(data))
	if strings.HasPrefix(text, "{") {
		return []byte(text)
	}
	if prefixEnd := strings.Index(text, ":\""); prefixEnd >= 0 && strings.HasSuffix(text, "\"") {
		return []byte(strings.TrimSuffix(text[prefixEnd+2:], "\""))
	}
	return []byte(text)
}
