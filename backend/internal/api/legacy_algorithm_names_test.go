package api_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"grid-route-optimizer/internal/api"
	"grid-route-optimizer/internal/optimization"
)

func TestLegacyNamesRemainAcceptedAndEchoed(t *testing.T) {
	server := api.NewServer(optimization.NewService(optimization.NewDefaultRegistry()), "http://localhost:5173")
	for _, name := range []string{"ls-mcpp", "ls-mcpp-overlap-pure", "ls-mcpp-overlap"} {
		t.Run(name, func(t *testing.T) {
			for _, request := range []struct {
				path, body string
			}{
				{"/api/simulate", `{"grid":{"cols":1,"rows":1,"activeVertices":["0,0"]},"startPoints":["0,0"],"algorithm":"` + name + `"}`},
				{"/api/benchmark", `{"randomBoard":{"cols":2,"rows":2,"obstaclePercent":0,"robotCount":1},"algorithm":"` + name + `","seedCount":1,"timeLimitMs":1}`},
			} {
				recorder := httptest.NewRecorder()
				server.Routes().ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, request.path, strings.NewReader(request.body)))
				if recorder.Code != http.StatusOK {
					t.Fatalf("%s: HTTP %d: %s", request.path, recorder.Code, recorder.Body)
				}
				var response struct {
					Algorithm string `json:"algorithm"`
				}
				if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
					t.Fatal(err)
				}
				if response.Algorithm != name {
					t.Fatalf("%s: algorithm = %q, want %q", request.path, response.Algorithm, name)
				}
			}
		})
	}
}
