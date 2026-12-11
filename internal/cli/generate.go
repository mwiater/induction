// Package cli defines Induction's command-line interface.
package cli

import (
	"fmt"

	induction "github.com/mwiater/induction"
	"github.com/spf13/cobra"
)

// newDashboardCommand performs the internal operation described by its signature.
func newDashboardCommand() *cobra.Command {
	dashboard := &cobra.Command{Use: "dashboard", Short: "manage generated dashboard artifacts"}
	generator := &cobra.Command{
		Use:   "generate",
		Short: "generate dashboard metrics from persisted sessions",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			metrics, err := induction.GenerateDashboardMetrics(induction.DashboardGenerateOptions{})
			if err != nil {
				return err
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Dashboard generated: %s\nMetrics: %s\nSessions: %d\nSnapshots: %d\nModels: %d\n", induction.DefaultDashboardHTMLPath, induction.DefaultDashboardMetricsPath, metrics.Source.SessionsLoaded, metrics.Source.SnapshotsIncluded, metrics.Source.Models)
			if metrics.Source.SnapshotsSkipped > 0 {
				_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Skipped snapshots: %d\n", metrics.Source.SnapshotsSkipped)
			}
			if metrics.PublishedEvalsFound {
				_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Published evaluations: found and embedded from %s\n", metrics.PublishedEvalsPath)
			} else {
				_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Published evaluations: not found at %s\n", metrics.PublishedEvalsPath)
			}
			return nil
		},
	}
	dashboard.AddCommand(generator)
	return dashboard
}
