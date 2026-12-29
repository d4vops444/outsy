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

	"github.com/d4vops444/outsy/backend/internal/places"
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

// TestPlaceCategoryMatchesTaxonomy checks that the enum of the field category of the Place schema
// is exactly places.Categories() (#57) and that the field is required. The taxonomy is defined
// once, in Go; the contract
// copies it, and this test is what stops the copy from drifting.
func TestPlaceCategoryMatchesTaxonomy(t *testing.T) {
	t.Parallel()
	_, file, _, _ := runtime.Caller(0)
	b, err := os.ReadFile(filepath.Join(filepath.Dir(file), "..", "..", "..", "api", "openapi.yaml"))
	if err != nil {
		t.Fatalf("cannot read the contract: %v", err)
	}
	var spec struct {
		Components struct {
			Schemas struct {
				Place struct {
					Required   []string `yaml:"required"`
					Properties struct {
						Category struct {
							Enum []string `yaml:"enum"`
						} `yaml:"category"`
					} `yaml:"properties"`
				} `yaml:"Place"`
			} `yaml:"schemas"`
		} `yaml:"components"`
	}
	if err := yaml.Unmarshal(b, &spec); err != nil {
		t.Fatalf("the contract is not valid YAML: %v", err)
	}
	place := spec.Components.Schemas.Place

	var want []string
	for _, c := range places.Categories() {
		want = append(want, string(c))
	}
	if !slices.Equal(slices.Sorted(slices.Values(place.Properties.Category.Enum)), slices.Sorted(slices.Values(want))) {
		t.Errorf("Place.category enum = %v, places.Categories() = %v", place.Properties.Category.Enum, want)
	}
	if !slices.Contains(place.Required, "category") {
		t.Errorf("Place.required = %v, want category in it", place.Required)
	}
}
