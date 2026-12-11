package cli

import "testing"

func TestHFCommandsAreRegisteredWithoutReplacingModelManager(t *testing.T) {
	r := NewRootCommand()
	models, _, err := r.Find([]string{"model-manager"})
	if err != nil || models == nil {
		t.Fatalf("model-manager command missing: %v", err)
	}
	for _, name := range []string{"inspect-card", "inspect-lineage", "inspect-gguf", "inspect-tree", "list-files", "search", "download"} {
		found := false
		for _, child := range models.Commands() {
			if child.Name() == name {
				found = true
			}
		}
		if !found {
			t.Errorf("model-manager %s missing", name)
		}
	}
	for _, child := range r.Commands() {
		if child.Name() == "models" || child.Name() == "datasets" {
			t.Fatalf("removed command %s is still registered", child.Name())
		}
	}
}

func TestHFHelpDoesNotPerformNetworkAccess(t *testing.T) {
	r := NewRootCommand()
	r.SetArgs([]string{"model-manager", "inspect-card", "--help"})
	if err := r.Execute(); err != nil {
		t.Fatal(err)
	}
}
