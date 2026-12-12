//go:build integration

package main

import (
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"go.yaml.in/yaml/v3"
)

// TestErrorCodesMatchContract checks that the keys of errorMessages (the codes the tests
// know) are exactly the values of the enum of the field code of the Error schema in
// api/openapi.yaml. It does not compare the messages. It is an integration test only
// because the unit command mounts backend/ alone, and this needs api/ too.
func TestErrorCodesMatchContract(t *testing.T) {
	t.Parallel()
	_, file, _, _ := runtime.Caller(0) // like dbtest: independent of the working directory
	path := filepath.Join(filepath.Dir(file), "..", "..", "..", "api", "openapi.yaml")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("cannot read the contract (the integration command must mount api/ at /src/api, see backend/README.md): %v", err)
	}
	var spec struct {
		Components struct {
			Schemas struct {
				Error struct {
					Properties struct {
						Code struct {
							Enum []string `yaml:"enum"`
						} `yaml:"code"`
					} `yaml:"properties"`
				} `yaml:"Error"`
			} `yaml:"schemas"`
		} `yaml:"components"`
	}
	if err := yaml.Unmarshal(b, &spec); err != nil {
		t.Fatalf("the contract is not valid YAML: %v", err)
	}
	enum := spec.Components.Schemas.Error.Properties.Code.Enum
	if len(enum) == 0 {
		t.Fatal("no enum found at components.schemas.Error.properties.code")
	}

	known := slices.Sorted(maps.Keys(errorMessages))
	if want := slices.Sorted(slices.Values(enum)); !slices.Equal(known, want) {
		t.Errorf("errorMessages keys = %v, contract enum = %v: a code is missing on one side", known, want)
	}
}
