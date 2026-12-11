package cli

import (
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func TestBoolWord(t *testing.T) {
	if boolWord(true) != "enabled" || boolWord(false) != "disabled" {
		t.Fatal("unexpected boolean labels")
	}
}

func TestPipelineGenerateValidatesRequiredInputs(t *testing.T) {
	configPath := "induction.yaml"
	command := newPipelineCommand(&configPath)
	var generate *cobra.Command
	for _, child := range command.Commands() {
		if child.Name() == "generate" {
			generate = child
			break
		}
	}
	if generate == nil {
		t.Fatal("generate command missing")
	}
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

func TestListCommandsSimplePrintsSortedExecutableCommands(t *testing.T) {
	root := NewRootCommand()
	var output strings.Builder
	root.SetOut(&output)
	root.SetArgs([]string{"tools", "list-commands", "--simple"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(output.String()), "\n")
	if len(lines) == 0 || lines[0] != "induction database check" {
		t.Fatalf("unexpected simple command output: %q", output.String())
	}
	for i := 1; i < len(lines); i++ {
		if lines[i-1] > lines[i] {
			t.Fatalf("commands are not sorted: %q before %q", lines[i-1], lines[i])
		}
	}
	for _, line := range lines {
		if line == "induction model-manager" || line == "induction pipelines" || strings.Contains(line, "  ") {
			t.Fatalf("non-executable or indented command in simple output: %q", line)
		}
	}
}

func TestListCommandsTableSeparatesRequiredAndOptionalFlags(t *testing.T) {
	root := NewRootCommand()
	var output strings.Builder
	root.SetOut(&output)
	root.SetArgs([]string{"tools", "list-commands"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "REQUIRED FLAGS") || !strings.Contains(output.String(), "OPTIONAL FLAGS") {
		t.Fatalf("flag columns missing from output: %q", output.String())
	}
	if !strings.Contains(output.String(), "induction pipelines sync") || !strings.Contains(output.String(), "--store") {
		t.Fatalf("required store flag missing from output: %q", output.String())
	}
}
