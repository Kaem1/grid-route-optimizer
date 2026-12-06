package api_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"grid-route-optimizer/internal/api"
	"grid-route-optimizer/internal/optimization"
)

func TestTestBoardsHTTP(t *testing.T) {
	server := api.NewServer(optimization.NewService(optimization.NewDefaultRegistry()), "http://localhost:5173")
	recorder := httptest.NewRecorder()
	server.Routes().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/test-boards", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("HTTP %d: %s", recorder.Code, recorder.Body)
	}
	var response api.TestBoardsResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if len(response.Boards) != 6 {
		t.Fatalf("got %d boards, want 6", len(response.Boards))
	}
	for _, board := range response.Boards {
		if board.Name == "" || board.ActiveCells < 1 || board.RobotCount < 1 {
			t.Errorf("invalid board metadata: %+v", board)
		}
	}
}

func TestBenchmarkHTTPReturnsMeanMetrics(t *testing.T) {
	server := api.NewServer(optimization.NewService(optimization.NewDefaultRegistry()), "http://localhost:5173")
	body, err := json.Marshal(api.BenchmarkRequest{
		BoardName:     "rectangle",
		Algorithm:     "ls-mcpp",
		SeedStart:     91,
		SeedCount:     2,
		TimeLimitMs:   1,
		ReturnToStart: false,
	})
	if err != nil {
		t.Fatal(err)
	}
	recorder := httptest.NewRecorder()
	server.Routes().ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/api/benchmark", bytes.NewReader(body)))
	if recorder.Code != http.StatusOK {
		t.Fatalf("HTTP %d: %s", recorder.Code, recorder.Body)
	}
	var result api.BenchmarkResultDTO
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.BoardName != "rectangle" || result.Algorithm != "ls-mcpp" || result.SeedCount != 2 ||
		result.MakespanMean <= 0 || result.ElapsedSecondsMean < 0 || result.GapPercentMean < 0 {
		t.Fatalf("unexpected benchmark result: %+v", result)
	}
}

func TestRandomBenchmarkHTTP(t *testing.T) {
	server := api.NewServer(optimization.NewService(optimization.NewDefaultRegistry()), "http://localhost:5173")
	body := `{"randomBoard":{"cols":5,"rows":5,"obstaclePercent":20,"robotCount":1},"algorithm":"ls-mcpp","seedStart":7,"seedCount":2,"timeLimitMs":1}`
	recorder := httptest.NewRecorder()
	server.Routes().ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/api/benchmark", bytes.NewBufferString(body)))
	if recorder.Code != http.StatusOK {
		t.Fatalf("HTTP %d: %s", recorder.Code, recorder.Body)
	}
	var result api.BenchmarkResultDTO
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.SeedCount != 2 || result.BoardName == "" || result.MakespanMean <= 0 {
		t.Fatalf("unexpected random benchmark result: %+v", result)
	}
}

func TestBenchmarkThesisVariants(t *testing.T) {
	server := api.NewServer(optimization.NewService(optimization.NewDefaultRegistry()), "http://localhost:5173")
	for _, algorithm := range []string{"ls-mcpp", "ls-mcpp-overlap-pure", "ls-mcpp-overlap"} {
		body, err := json.Marshal(api.BenchmarkRequest{BoardName: "rectangle", Algorithm: algorithm, SeedCount: 1, TimeLimitMs: 1})
		if err != nil {
			t.Fatal(err)
		}
		recorder := httptest.NewRecorder()
		server.Routes().ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/api/benchmark", bytes.NewReader(body)))
		if recorder.Code != http.StatusOK {
			t.Errorf("%s: HTTP %d: %s", algorithm, recorder.Code, recorder.Body)
		}
	}
}

func TestBenchmarkReturnsUnsupportedBoardError(t *testing.T) {
	server := api.NewServer(optimization.NewService(optimization.NewDefaultRegistry()), "http://localhost:5173")
	body := `{"boardName":"rectangle","algorithm":"stc-balanced-cuts","seedStart":1,"seedCount":1,"timeLimitMs":10}`
	recorder := httptest.NewRecorder()
	server.Routes().ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/api/benchmark", bytes.NewBufferString(body)))
	if recorder.Code != http.StatusUnprocessableEntity || !bytes.Contains(recorder.Body.Bytes(), []byte("unsupported board")) {
		t.Fatalf("expected explicit unsupported-board error; got HTTP %d: %s", recorder.Code, recorder.Body)
	}
}

func TestBenchmarkRejectsInvalidRequest(t *testing.T) {
	server := api.NewServer(optimization.NewService(optimization.NewDefaultRegistry()), "http://localhost:5173")
	for _, body := range []string{
		`{}`,
		`{"boardName":"missing","algorithm":"ls-mcpp","seedCount":1,"timeLimitMs":100}`,
		`{"randomBoard":{"cols":3,"rows":2,"obstaclePercent":101,"robotCount":1},"algorithm":"ls-mcpp","seedCount":1,"timeLimitMs":100}`,
		`{"boardName":"rectangle","algorithm":"not-an-algorithm","seedCount":1,"timeLimitMs":100}`,
		`{"boardName":"rectangle","algorithm":"ls-mcpp","seedCount":101,"timeLimitMs":100}`,
		`{"boardName":"rectangle","algorithm":"ls-mcpp","seedCount":1,"timeLimitMs":30001}`,
	} {
		recorder := httptest.NewRecorder()
		server.Routes().ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/api/benchmark", bytes.NewBufferString(body)))
		if recorder.Code < http.StatusBadRequest {
			t.Errorf("body %s: got HTTP %d: %s", body, recorder.Code, recorder.Body)
		}
	}
}
