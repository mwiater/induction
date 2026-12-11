package cli

import (
	"context"
	"fmt"

	"github.com/charmbracelet/bubbletea"
	"github.com/mwiater/induction/internal/configsource"
	"github.com/spf13/cobra"
)

type removePipelineModel struct {
	resolver   *configsource.Resolver
	ctx        context.Context
	pipelines  []configsource.PipelineRecord
	selected   int
	confirming bool
	deleting   bool
	err        error
}

type removePipelineListMsg struct {
	pipelines []configsource.PipelineRecord
}

type removePipelineErrorMsg struct{ err error }

func newPostgresqlRemoveCommand(configPath *string) *cobra.Command {
	command := &cobra.Command{
		Use:   "remove NAME",
		Short: "remove a PostgreSQL pipeline interactively",
		Long:  "Open an interactive list of current PostgreSQL pipelines. Use Up/Down or arrow keys to select a row, press Enter, then press y to delete or n to cancel. After either choice, the list remains available; successful deletion refreshes it.",
		Example: `  induction pipelines remove --store postgres
  induction --config production.yaml pipelines remove --store postgres`,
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
			model := removePipelineModel{resolver: resolver, pipelines: pipelines, ctx: cmd.Context()}
			program := tea.NewProgram(model, tea.WithContext(cmd.Context()), tea.WithInput(cmd.InOrStdin()), tea.WithOutput(cmd.OutOrStdout()))
			_, err = program.Run()
			resolver.Close()
			return err
		},
	}
	markRequiredFlagsForDisplay(command, "store")
	return command
}

func (m removePipelineModel) Init() tea.Cmd { return nil }

func (m removePipelineModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		if m.deleting {
			return m, nil
		}
		if m.confirming {
			switch msg.String() {
			case "y", "Y":
				if len(m.pipelines) == 0 {
					m.confirming = false
					return m, nil
				}
				m.deleting = true
				name := m.pipelines[m.selected].Name
				return m, func() tea.Msg {
					if err := m.resolver.RemovePipeline(m.ctx, name); err != nil {
						return removePipelineErrorMsg{err: err}
					}
					pipelines, err := m.resolver.ListPipelines(m.ctx)
					if err != nil {
						return removePipelineErrorMsg{err: err}
					}
					return removePipelineListMsg{pipelines: pipelines}
				}
			case "n", "N", "esc":
				m.confirming = false
				return m, nil
			}
			return m, nil
		}
		switch msg.String() {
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
			if len(m.pipelines) > 0 {
				m.confirming = true
			}
		}
	case removePipelineListMsg:
		m.pipelines = msg.pipelines
		m.deleting = false
		m.confirming = false
		m.err = nil
		if m.selected >= len(m.pipelines) {
			m.selected = max(0, len(m.pipelines)-1)
		}
	case removePipelineErrorMsg:
		m.deleting = false
		m.err = msg.err
	}
	return m, nil
}

func (m removePipelineModel) View() string {
	if m.err != nil {
		return fmt.Sprintf("PostgreSQL error: %v\n\nPress q or Esc to exit.\n", m.err)
	}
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
	view += "\nUp/Down: select  Enter: remove  q/Esc: quit\n"
	if m.confirming {
		view += fmt.Sprintf("\nDelete %q? [y/N] ", m.pipelines[m.selected].Name)
	}
	if m.deleting {
		view += "\nDeleting and refreshing...\n"
	}
	return view
}
