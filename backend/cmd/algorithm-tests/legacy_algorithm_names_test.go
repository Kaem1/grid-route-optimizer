package main

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestExperimentAcceptsAndEchoesLegacyNames(t *testing.T) {
	for _, name := range []string{"ls-mcpp", "ls-mcpp-overlap-pure", "ls-mcpp-overlap"} {
		t.Run(name, func(t *testing.T) {
			var output bytes.Buffer
			err := run(&output, []string{"experiment", "-size", "2", "-seed", "7", "-algorithm", name, "-max-iterations", "1"})
			if err != nil {
				t.Fatal(err)
			}
			var result experimentResult
			if err := json.Unmarshal(output.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if result.Algorithm != name {
				t.Fatalf("algorithm = %q, want %q", result.Algorithm, name)
			}
		})
	}
}
