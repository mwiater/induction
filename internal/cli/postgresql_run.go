package cli

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mwiater/induction/internal/configsource"
	"github.com/spf13/cobra"
)

type runPipelineModel struct {
	pipelines []configsource.PipelineRecord
	selected  int
	reference string
}

// newPostgresqlRunCommand constructs the interactive remote pipeline runner.
func newPostgresqlRunCommand(configPath *string) *cobra.Command {
	return &cobra.Command{
		Use:   "runPipelines",
		Short: "select and execute a PostgreSQL pipeline",
		Long:  "Open an interactive list of current PostgreSQL pipelines. Use Up/Down or arrow keys to select a pipeline and press Enter to execute it through the same pipeline path as --pipeline postgres://NAME.",
		Example: `  induction postgresql runPipelines
  induction --config production.yaml postgresql runPipelines`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, resolver, err := loadPostgresResolver(*configPath)
			if err != nil {
				return err
			}
			pipelines, err := resolver.ListPipelines(cmd.Context())
			if err != nil {
				resolver.Close()
				return err
			}
			model := runPipelineModel{pipelines: pipelines}
			program := tea.NewProgram(model, tea.WithContext(cmd.Context()), tea.WithInput(cmd.InOrStdin()), tea.WithOutput(cmd.OutOrStdout()))
			finalModel, err := program.Run()
			resolver.Close()
			if err != nil {
				return err
			}
			selected := finalModel.(runPipelineModel).reference
			if selected == "" {
				return nil
			}
			return runInference(cmd.Context(), inferenceFlags{config: *configPath, pipeline: selected}, cmd.InOrStdin(), cmd.OutOrStdout())
		},
	}
}

func (m runPipelineModel) Init() tea.Cmd { return nil }

func (m runPipelineModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	key, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	switch key.String() {
	case "q", "ctrl+c", "esc":
		return m, tea.Quit
	case "up", "k":
		if m.selected > 0 {
			m.selected--
		}
	case "down", "j":
		if m.selected+1 < len(m.pipelines) {
			m.selected++
		}
	case "enter":
		if len(m.pipelines) == 0 {
			return m, nil
		}
		reference, err := configsource.PostgresReference(m.pipelines[m.selected].Name)
		if err == nil {
			m.reference = reference
			return m, tea.Quit
		}
	}
	return m, nil
}

func (m runPipelineModel) View() string {
	if len(m.pipelines) == 0 {
		return "No PostgreSQL pipelines.\n\nPress q or Esc to exit.\n"
	}
	view := "PostgreSQL pipelines\n\n"
	for i, pipeline := range m.pipelines {
		marker := "  "
		if i == m.selected {
			marker = "> "
		}
		view += fmt.Sprintf("%s%s (v%d)\n", marker, pipeline.Name, pipeline.Version)
	}
	view += "\nUp/Down: select  Enter: execute  q/Esc: quit\n"
	return view
}
