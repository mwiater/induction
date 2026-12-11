package cli

import "github.com/spf13/cobra"

func newToolsCommand(root *cobra.Command) *cobra.Command {
	tools := &cobra.Command{Use: "tools", Short: "use Induction utility tools"}
	tools.AddCommand(newApplicationToolsListCommand())
	tools.AddCommand(newListCommandsCommand(root))

	dashboard := newDashboardCommand()
	if len(dashboard.Commands()) == 1 {
		generate := dashboard.Commands()[0]
		generate.Use = "generate-dashboard"
		tools.AddCommand(generate)
	}

	tools.AddCommand(newUICommand())

	pdf := newPDFCommand()
	if len(pdf.Commands()) == 1 {
		preview := pdf.Commands()[0]
		preview.Use = "preview-pdf"
		tools.AddCommand(preview)
	}
	return tools
}
