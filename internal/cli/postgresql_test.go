package cli

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mwiater/induction/internal/configsource"
	"github.com/spf13/cobra"
)

func TestPostgresqlCommandRegistersUtilities(t *testing.T) {
	command := newPostgresqlCommand(new(string))
	want := map[string]bool{"listPipelines": true, "showPipelines": true, "validatePipelines": true, "exportPipelines": true, "comparePipelines": true, "check": true, "syncPipelines": true, "addPipelines": true, "removePipelines": true, "runPipelines": true}
	for _, child := range command.Commands() {
		if !want[child.Name()] {
			t.Errorf("unexpected PostgreSQL command %q", child.Name())
		}
		if strings.TrimSpace(child.Long) == "" || strings.TrimSpace(child.Example) == "" {
			t.Errorf("PostgreSQL command %q lacks detailed help", child.Name())
		}
		delete(want, child.Name())
	}
	for name := range want {
		t.Errorf("missing PostgreSQL command %q", name)
	}
}

func TestRunPipelineModelSelectsRemoteReferenceOnEnter(t *testing.T) {
	model := runPipelineModel{pipelines: []configsource.PipelineRecord{{Name: "research"}, {Name: "cross-domain-research"}}}
	updated, command := model.Update(tea.KeyMsg{Type: tea.KeyDown})
	if command != nil {
		t.Fatal("down navigation returned a command")
	}
	model = updated.(runPipelineModel)
	updated, command = model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if command == nil {
		t.Fatal("enter did not quit the selector")
	}
	model = updated.(runPipelineModel)
	if model.reference != "postgres://cross-domain-research" {
		t.Fatalf("selected reference = %q", model.reference)
	}
}

func TestRemovePipelineModelNavigationAndConfirmation(t *testing.T) {
	model := removePipelineModel{pipelines: []configsource.PipelineRecord{{Name: "first"}, {Name: "second"}}}
	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyDown})
	model = updated.(removePipelineModel)
	if model.selected != 1 {
		t.Fatalf("selected index = %d", model.selected)
	}
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = updated.(removePipelineModel)
	if !model.confirming || !strings.Contains(model.View(), `Delete "second"?`) {
		t.Fatalf("confirmation state = %#v, view=%q", model, model.View())
	}
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	model = updated.(removePipelineModel)
	if model.confirming {
		t.Fatal("negative confirmation did not return to list")
	}
}

func TestPostgresqlCommandRejectsUnexpectedArguments(t *testing.T) {
	command := newPostgresqlCommand(new(string))
	var check *cobra.Command
	for _, child := range command.Commands() {
		if child.Name() == "check" {
			check = child
		}
	}
	if check == nil {
		t.Fatal("check command not registered")
	}
	if err := check.Args(check, []string{"unexpected"}); err == nil {
		t.Fatal("check accepted an unexpected argument")
	}
}
