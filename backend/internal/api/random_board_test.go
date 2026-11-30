package api_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"grid-route-optimizer/internal/api"
	"grid-route-optimizer/internal/graph"
	"grid-route-optimizer/internal/grid"
	"grid-route-optimizer/internal/optimization"
)

func TestGenerateRandomBoardHTTP(t *testing.T) {
	server := api.NewServer(optimization.NewService(optimization.NewDefaultRegistry()), "http://localhost:5173")
	recorder := httptest.NewRecorder()
	server.Routes().ServeHTTP(recorder, httptest.NewRequest(
		http.MethodPost,
		"/api/boards/random",
		strings.NewReader(`{"size":10}`),
	))
	if recorder.Code != http.StatusOK {
		t.Fatalf("HTTP %d: %s", recorder.Code, recorder.Body)
	}

	var response api.RandomBoardResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Grid.Cols != 10 || response.Grid.Rows != 10 || len(response.StartPoints) != 2 {
		t.Fatalf("unexpected generated board response: %+v", response)
	}
	spec := grid.GridSpec{
		Cols:           response.Grid.Cols,
		Rows:           response.Grid.Rows,
		ActiveVertices: response.Grid.ActiveVertices,
		Walls:          response.Grid.Walls,
	}
	g, err := grid.Build(spec)
	if err != nil {
		t.Fatal(err)
	}
	seenStarts := make(map[string]bool, len(response.StartPoints))
	for _, start := range response.StartPoints {
		if !g.HasVertex(graph.VertexID(start)) || seenStarts[start] {
			t.Fatalf("invalid or duplicate start point %q", start)
		}
		seenStarts[start] = true
	}
	if !boardIsConnected(g, graph.VertexID(response.StartPoints[0])) {
		t.Fatal("generated board is disconnected")
	}
}

func TestGenerateRandomBoardRejectsInvalidRequest(t *testing.T) {
	server := api.NewServer(optimization.NewService(optimization.NewDefaultRegistry()), "http://localhost:5173")
	for _, body := range []string{`{"size":1}`, `{"size":301}`, `{}`} {
		recorder := httptest.NewRecorder()
		server.Routes().ServeHTTP(recorder, httptest.NewRequest(
			http.MethodPost,
			"/api/boards/random",
			strings.NewReader(body),
		))
		if recorder.Code != http.StatusBadRequest {
			t.Errorf("body %s: got HTTP %d: %s", body, recorder.Code, recorder.Body)
		}
	}
}

func boardIsConnected(g *graph.Graph, start graph.VertexID) bool {
	visited := map[graph.VertexID]bool{start: true}
	queue := []graph.VertexID{start}
	for head := 0; head < len(queue); head++ {
		for _, neighbor := range g.Neighbors(queue[head]) {
			if !visited[neighbor] {
				visited[neighbor] = true
				queue = append(queue, neighbor)
			}
		}
	}
	return len(visited) == g.VertexCount()
}
