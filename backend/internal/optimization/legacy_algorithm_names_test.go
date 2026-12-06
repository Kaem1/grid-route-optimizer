package optimization_test

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"grid-route-optimizer/internal/grid"
	"grid-route-optimizer/internal/optimization"
)

func TestLegacyAlgorithmNamesPreserveVariantAndSolution(t *testing.T) {
	tests := []struct {
		legacy, canonical string
		wantBaseline      bool
	}{
		{"ls-mcpp", optimization.DisjointAlgorithm, false},
		{"ls-mcpp-overlap-pure", optimization.PureOverlapAlgorithm, false},
		{"ls-mcpp-overlap", optimization.HybridAlgorithm, true},
	}
	spec := grid.GridSpec{Cols: 2, Rows: 2, ActiveVertices: []string{"0,0", "1,0", "0,1", "1,1"}}
	for _, test := range tests {
		t.Run(test.canonical, func(t *testing.T) {
			trace := &optimization.SolveTrace{}
			service := optimization.NewService(optimization.NewRegistry(
				optimization.DisjointOptimizer{MaxIterations: 20},
				optimization.OverlapOptimizer{MaxIterations: 20, Trace: trace},
			))
			if names := service.AlgorithmNames(); slices.Contains(names, test.legacy) || !slices.Contains(names, test.canonical) {
				t.Fatalf("legacy name advertised or canonical name missing in %v", names)
			}
			if !service.SupportsAlgorithm(test.legacy) || !service.SupportsAlgorithm(test.canonical) {
				t.Fatal("legacy or canonical name not supported")
			}
			for _, closed := range []bool{false, true} {
				legacy, err := service.SimulateWithOptions(spec, []string{"0,0", "1,1"}, test.legacy, closed, 17, time.Hour)
				if err != nil {
					t.Fatal(err)
				}
				if test.canonical != optimization.DisjointAlgorithm && (trace.Baseline != nil) != test.wantBaseline {
					t.Fatalf("baseline present = %t, want %t", trace.Baseline != nil, test.wantBaseline)
				}
				current, err := service.SimulateWithOptions(spec, []string{"0,0", "1,1"}, test.canonical, closed, 17, time.Hour)
				if err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(legacy, current) {
					t.Fatalf("legacy and canonical results differ: %+v vs %+v", legacy, current)
				}
			}
		})
	}
}
