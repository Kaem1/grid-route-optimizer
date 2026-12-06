package test_boards

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	"grid-route-optimizer/internal/graph"
	"grid-route-optimizer/internal/grid"
)

type Board struct {
	Name        string
	Grid        grid.GridSpec
	StartPoints []string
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

func LoadAll() ([]Board, error) {
	entries, err := Files.ReadDir(".")
	if err != nil {
		return nil, fmt.Errorf("cannot read test boards: %w", err)
	}

	boards := make([]Board, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".txt") {
			continue
		}
		board, err := load(entry)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", entry.Name(), err)
		}
		boards = append(boards, board)
	}
	if len(boards) == 0 {
		return nil, fmt.Errorf("no .txt boards in internal/test_boards")
	}
	return boards, nil
}

func Load(name string) (Board, error) {
	if name == "" || filepath.Base(name) != name {
		return Board{}, fmt.Errorf("unknown test board %q", name)
	}
	board, err := loadFile(name + ".txt")
	if err != nil {
		return Board{}, fmt.Errorf("unknown or invalid test board %q: %w", name, err)
	}
	return board, nil
}

func load(entry fs.DirEntry) (Board, error) {
	return loadFile(entry.Name())
}

func loadFile(filename string) (Board, error) {
	data, err := Files.ReadFile(filename)
	if err != nil {
		return Board{}, err
	}
	data = unwrapBoardJSON(data)
	var file boardFile
	if err := json.Unmarshal(data, &file); err != nil {
		return Board{}, fmt.Errorf("invalid JSON: %w", err)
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
		return Board{}, fmt.Errorf("invalid grid: %w", err)
	}
	if len(file.StartPoints) == 0 {
		return Board{}, fmt.Errorf("no start points")
	}
	seen := make(map[string]bool, len(file.StartPoints))
	for _, start := range file.StartPoints {
		if !g.HasVertex(graph.VertexID(start)) {
			return Board{}, fmt.Errorf("start point %q is not an active cell", start)
		}
		if seen[start] {
			return Board{}, fmt.Errorf("duplicate start point %q", start)
		}
		seen[start] = true
	}
	return Board{
		Name:        strings.TrimSuffix(filepath.Base(filename), filepath.Ext(filename)),
		Grid:        spec,
		StartPoints: file.StartPoints,
	}, nil
}

func unwrapBoardJSON(data []byte) []byte {
	text := strings.TrimSpace(string(data))
	if strings.HasPrefix(text, "{") {
		return []byte(text)
	}
	if prefixEnd := strings.Index(text, `:"`); prefixEnd >= 0 && strings.HasSuffix(text, `"`) {
		return []byte(strings.TrimSuffix(text[prefixEnd+2:], `"`))
	}
	return []byte(text)
}
