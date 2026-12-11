package cli

import (
	"strings"
	"testing"
)

func TestBoolWord(t *testing.T) {
	if boolWord(true) != "enabled" || boolWord(false) != "disabled" {
		t.Fatal("unexpected boolean labels")
	}
}

func TestPipelineGenerateValidatesRequiredInputs(t *testing.T) {
	configPath := "induction.yaml"
	command := newPipelineCommand(&configPath)
	generate := command.Commands()[0]
	if err := generate.RunE(generate, nil); err == nil || !strings.Contains(err.Error(), "--model is required") {
		t.Fatalf("missing model error = %v", err)
	}
	if err := generate.Flags().Set("model", "model-a"); err != nil {
		t.Fatal(err)
	}
	if err := generate.RunE(generate, nil); err == nil || !strings.Contains(err.Error(), "exactly one") {
		t.Fatalf("missing prompt error = %v", err)
	}
	if err := generate.Flags().Set("prompt", "hello"); err != nil {
		t.Fatal(err)
	}
	if err := generate.RunE(generate, nil); err == nil || !strings.Contains(err.Error(), "--output is required") {
		t.Fatalf("missing output error = %v", err)
	}
}

func TestNewDashboardCommandShape(t *testing.T) {
	command := newDashboardCommand()
	if command.Use != "dashboard" || len(command.Commands()) != 1 || command.Commands()[0].Use != "generate" {
		t.Fatalf("unexpected dashboard command: %s %#v", command.Use, command.Commands())
	}
}
