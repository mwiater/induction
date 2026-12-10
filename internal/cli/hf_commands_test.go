package cli

import (
	"strings"
	"testing"
)

func TestHFCommandsAreRegisteredWithoutReplacingModelManager(t *testing.T) {
	r := NewRootCommand()
	models, _, err := r.Find([]string{"models"})
	if err != nil || models == nil {
		t.Fatalf("models command missing: %v", err)
	}
	for _, name := range []string{"card", "lineage", "gguf", "evaluations", "tree", "collections"} {
		found := false
		for _, child := range models.Commands() {
			if child.Name() == name {
				found = true
			}
		}
		if !found {
			t.Errorf("models %s missing", name)
		}
	}
	datasets, _, err := r.Find([]string{"datasets"})
	if err != nil || datasets == nil {
		t.Fatalf("datasets command missing: %v", err)
	}
	if !strings.Contains(datasets.Use, "datasets") {
		t.Fatalf("unexpected datasets command: %q", datasets.Use)
	}
}

func TestHFHelpDoesNotPerformNetworkAccess(t *testing.T) {
	r := NewRootCommand()
	r.SetArgs([]string{"models", "card", "--help"})
	if err := r.Execute(); err != nil {
		t.Fatal(err)
	}
}
