package induction

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestPipelineSchemaIsReadableAndCoversRegisteredTransforms(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("../../pipelines", "pipeline.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var schema map[string]any
	if err := json.Unmarshal(data, &schema); err != nil {
		t.Fatalf("schema is not valid JSON: %v", err)
	}
	if schema["$schema"] != "https://json-schema.org/draft/2020-12/schema" {
		t.Fatalf("schema draft = %v", schema["$schema"])
	}
	defs, ok := schema["$defs"].(map[string]any)
	if !ok {
		t.Fatal("schema has no $defs")
	}
	step, ok := defs["step"].(map[string]any)
	if !ok {
		t.Fatal("schema has no step definition")
	}
	properties, ok := step["properties"].(map[string]any)
	if !ok {
		t.Fatal("step has no properties")
	}
	transform, ok := properties["transform"].(map[string]any)
	if !ok {
		t.Fatal("step transform is not documented")
	}
	values, ok := transform["enum"].([]any)
	if !ok || len(values) != 7 {
		t.Fatalf("registered transform count = %d, want 7", len(values))
	}
	for _, value := range values {
		if _, ok := value.(string); !ok {
			t.Fatalf("transform enum contains non-string value %v", value)
		}
	}
}

func TestPipelineSchemaRootExamplesHaveNativeValidationCoverage(t *testing.T) {
	paths, err := filepath.Glob("../../pipelines/*.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) != 39 {
		t.Fatalf("root pipeline count = %d, want 39", len(paths))
	}
	for _, path := range paths {
		if _, err := LoadPipeline(path); err != nil {
			t.Errorf("%s: native validation failed: %v", path, err)
		}
	}
}
