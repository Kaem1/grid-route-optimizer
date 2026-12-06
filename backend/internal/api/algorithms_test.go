package api_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"grid-route-optimizer/internal/api"
	"grid-route-optimizer/internal/optimization"
)

func TestDefaultAlgorithmsHTTP(t *testing.T) {
	server := api.NewServer(optimization.NewService(optimization.NewDefaultRegistry()), "http://localhost:5173")
	handler := server.Routes()
	list := httptest.NewRecorder()
	handler.ServeHTTP(list, httptest.NewRequest(http.MethodGet, "/api/algorithms", nil))
	if list.Code != http.StatusOK {
		t.Fatalf("algorithm list: HTTP %d: %s", list.Code, list.Body)
	}
	var response struct {
		Algorithms []string `json:"algorithms"`
	}
	if err := json.Unmarshal(list.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	want := []string{"ls-mcpp", "ls-mcpp-overlap", "ls-mcpp-overlap-pure", "stc-balanced-cuts"}
	if !reflect.DeepEqual(response.Algorithms, want) {
		t.Fatalf("algorithms: got %v, want %v", response.Algorithms, want)
	}
	for _, name := range want {
		t.Run(name, func(t *testing.T) {
			request := map[string]any{
				"grid": map[string]any{
					"cols": 2, "rows": 2,
					"activeVertices": []string{"0,0", "1,0", "0,1", "1,1"},
					"walls":          []string{},
				},
				"startPoints": []string{"0,0", "1,1"},
				"algorithm":   name, "returnToStart": true,
			}
			body, err := json.Marshal(request)
			if err != nil {
				t.Fatal(err)
			}
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/api/simulate", bytes.NewReader(body)))
			if recorder.Code != http.StatusOK {
				t.Fatalf("HTTP %d: %s", recorder.Code, recorder.Body)
			}
			var result struct {
				Algorithm string `json:"algorithm"`
				Routes    []struct {
					StartPoint string   `json:"startPoint"`
					Vertices   []string `json:"vertices"`
				} `json:"routes"`
				Metrics struct {
					CoveredVertices int `json:"coveredVertices"`
				} `json:"metrics"`
			}
			if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if result.Algorithm != name || len(result.Routes) != 2 || result.Metrics.CoveredVertices != 4 {
				t.Fatalf("unexpected response: %s", recorder.Body)
			}
			for _, route := range result.Routes {
				if len(route.Vertices) == 0 || route.Vertices[0] != route.StartPoint ||
					route.Vertices[len(route.Vertices)-1] != route.StartPoint {
					t.Fatalf("route does not return to start: %v", route)
				}
			}
		})
	}
}

func TestSTCUnsupportedBoardHTTP(t *testing.T) {
	server := api.NewServer(optimization.NewService(optimization.NewDefaultRegistry()), "http://localhost:5173")
	body := `{"grid":{"cols":3,"rows":1,"activeVertices":["0,0","1,0","2,0"]},"startPoints":["0,0"],"algorithm":"stc-balanced-cuts"}`
	recorder := httptest.NewRecorder()
	server.Routes().ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/api/simulate", strings.NewReader(body)))
	if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), "unsupported board") {
		t.Fatalf("expected explicit unsupported-board error; got HTTP %d: %s", recorder.Code, recorder.Body)
	}
}

func TestRemovedInputsAreRejectedHTTP(t *testing.T) {
	server := api.NewServer(optimization.NewService(optimization.NewDefaultRegistry()), "http://localhost:5173")
	for _, body := range []string{
		`{"grid":{"cols":1,"rows":1,"activeVertices":["0,0"]},"startPoints":["0,0"],"algorithm":"weighted-voronoi"}`,
		`{"grid":{"dimensions":3,"depth":1,"cols":1,"rows":1,"activeVertices":["0,0"]},"startPoints":["0,0"],"algorithm":"ls-mcpp"}`,
	} {
		recorder := httptest.NewRecorder()
		server.Routes().ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/api/simulate", strings.NewReader(body)))
		if recorder.Code != http.StatusBadRequest {
			t.Fatalf("expected rejected input; got HTTP %d: %s", recorder.Code, recorder.Body)
		}
	}
}
