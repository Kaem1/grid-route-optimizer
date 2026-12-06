package api_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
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

type recordingAlgorithm struct {
	problem *optimization.Problem
}

func (a recordingAlgorithm) Name() string { return "recording" }

func (a recordingAlgorithm) Solve(problem optimization.Problem) (optimization.Solution, error) {
	*a.problem = problem
	return optimization.Solution{}, nil
}

func TestSeededBoardMatchesSimulationAndBenchmark(t *testing.T) {
	var captured optimization.Problem
	server := api.NewServer(optimization.NewService(optimization.NewRegistry(recordingAlgorithm{problem: &captured})), "http://localhost:5173")
	handler := server.Routes()
	generated := httptest.NewRecorder()
	handler.ServeHTTP(generated, httptest.NewRequest(http.MethodPost, "/api/boards/random", strings.NewReader(
		`{"cols":10,"rows":8,"obstaclePercent":15,"robotCount":5,"seed":23}`,
	)))
	if generated.Code != http.StatusOK {
		t.Fatalf("generation HTTP %d: %s", generated.Code, generated.Body)
	}
	var response api.RandomBoardResponse
	if err := json.Unmarshal(generated.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(api.SimulateRequest{Grid: response.Grid, StartPoints: response.StartPoints, Algorithm: "recording"})
	if err != nil {
		t.Fatal(err)
	}
	simulation := httptest.NewRecorder()
	handler.ServeHTTP(simulation, httptest.NewRequest(http.MethodPost, "/api/simulate", strings.NewReader(string(payload))))
	if simulation.Code != http.StatusOK {
		t.Fatalf("simulation HTTP %d: %s", simulation.Code, simulation.Body)
	}
	simulationGraph, simulationStarts := captured.Graph, captured.StartPoints
	benchmark := httptest.NewRecorder()
	handler.ServeHTTP(benchmark, httptest.NewRequest(http.MethodPost, "/api/benchmark", strings.NewReader(
		`{"randomBoard":{"cols":10,"rows":8,"obstaclePercent":15,"robotCount":5},"algorithm":"recording","seedStart":23,"seedCount":1,"timeLimitMs":1}`,
	)))
	if benchmark.Code != http.StatusOK {
		t.Fatalf("benchmark HTTP %d: %s", benchmark.Code, benchmark.Body)
	}
	if !reflect.DeepEqual(simulationGraph, captured.Graph) || !reflect.DeepEqual(simulationStarts, captured.StartPoints) {
		t.Fatal("simulation and benchmark received different seeded boards")
	}
}

func TestGenerateRandomBoardRejectsInvalidRequest(t *testing.T) {
	server := api.NewServer(optimization.NewService(optimization.NewDefaultRegistry()), "http://localhost:5173")
	for _, body := range []string{
		`{"size":1}`, `{"size":301}`, `{}`,
		`{"size":10,"obstaclePercent":10}`,
		`{"size":10,"robotCount":2}`,
		`{"size":10,"obstaclePercent":-1,"robotCount":2}`,
		`{"size":10,"obstaclePercent":91,"robotCount":2}`,
		`{"size":10,"obstaclePercent":90,"robotCount":11}`,
		`{"size":10,"obstaclePercent":10,"robotCount":0}`,
	} {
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

func TestGenerateConfiguredRandomBoardHTTP(t *testing.T) {
	server := api.NewServer(optimization.NewService(optimization.NewDefaultRegistry()), "http://localhost:5173")
	for _, test := range []struct {
		body       string
		active     int
		startCount int
	}{
		{`{"size":10,"obstaclePercent":0,"robotCount":3}`, 100, 3},
		{`{"size":10,"obstaclePercent":30,"robotCount":7}`, 70, 7},
		{`{"size":10,"obstaclePercent":50,"robotCount":10}`, 50, 10},
		{`{"size":10,"obstaclePercent":90,"robotCount":10}`, 10, 10},
	} {
		recorder := httptest.NewRecorder()
		server.Routes().ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/api/boards/random", strings.NewReader(test.body)))
		if recorder.Code != http.StatusOK {
			t.Fatalf("%s: HTTP %d: %s", test.body, recorder.Code, recorder.Body)
		}
		var response api.RandomBoardResponse
		if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		if len(response.Grid.ActiveVertices) != test.active || len(response.StartPoints) != test.startCount || response.Grid.Walls == nil {
			t.Fatalf("%s: unexpected response %+v", test.body, response)
		}
		g, err := grid.Build(grid.GridSpec{Cols: response.Grid.Cols, Rows: response.Grid.Rows, ActiveVertices: response.Grid.ActiveVertices, Walls: response.Grid.Walls})
		if err != nil {
			t.Fatal(err)
		}
		seen := make(map[string]bool)
		for _, start := range response.StartPoints {
			if seen[start] || !g.HasVertex(graph.VertexID(start)) {
				t.Fatalf("invalid or duplicate start point %q", start)
			}
			seen[start] = true
		}
		if !boardIsConnected(g, graph.VertexID(response.StartPoints[0])) {
			t.Fatalf("%s: board is disconnected", test.body)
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
