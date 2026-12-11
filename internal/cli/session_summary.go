package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"

	induction "github.com/mwiater/induction"
	"github.com/spf13/cobra"
)

func newSummarizeSessionsCommand() *cobra.Command {
	var outputJSON bool
	command := &cobra.Command{
		Use:   "summarize",
		Args:  cobra.NoArgs,
		Short: "summarize persisted sessions, batches, and pipeline artifacts",
		RunE: func(cmd *cobra.Command, _ []string) error {
			summary, err := induction.BuildSessionSummary(induction.SessionSummaryOptions{})
			if err != nil {
				return err
			}
			if outputJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(summary)
			}
			return renderSessionSummary(cmd.OutOrStdout(), summary)
		},
	}
	command.Flags().BoolVar(&outputJSON, "json", false, "write JSON output")
	return command
}

func renderSessionSummary(out io.Writer, summary *induction.SessionSummary) error {
	if summary == nil {
		return nil
	}
	f := func(format string, args ...any) error { _, err := fmt.Fprintf(out, format, args...); return err }
	if err := f("Inference data summary\nGenerated: %s\n\n", summary.GeneratedAt.Format("2006-01-02T15:04:05Z07:00")); err != nil {
		return err
	}
	if err := f("Storage\n  Sessions:   %d files / %s\n  Batches:    %d files / %s\n  Artifacts:  %d files / %s / %d runs\n\n", summary.Sessions.Files, formatBytes(summary.Sessions.Bytes), summary.Batches.Files, formatBytes(summary.Batches.Bytes), summary.Artifacts.Files, formatBytes(summary.Artifacts.Bytes), summary.Artifacts.Runs); err != nil {
		return err
	}
	if err := f("Sessions\n  Loaded:     %d\n  Invalid:    %d\n  Errors:     %d\n  Snapshots:  %d\n  Messages:   %d\n  Input types: %s\n\n", summary.Sessions.Loaded, summary.Sessions.Invalid, summary.Sessions.Errors, summary.Sessions.Snapshots, summary.Sessions.Messages, formatCounts(summary.Sessions.InputTypes)); err != nil {
		return err
	}
	if err := f("Batches\n  Loaded:     %d\n  Invalid:    %d\n  Items:      %d (%d completed, %d failed, %d invalid)\n  Statuses:   %s\n\n", summary.Batches.Loaded, summary.Batches.Invalid, summary.Batches.Items, summary.Batches.Completed, summary.Batches.Failed, summary.Batches.InvalidItems, formatCounts(summary.Batches.ByStatus)); err != nil {
		return err
	}
	if len(summary.Failures) > 0 {
		if err := f("Failures\n"); err != nil {
			return err
		}
		for _, failure := range summary.Failures {
			if err := f("  %-20s %d\n", failure.Class, failure.Count); err != nil {
				return err
			}
		}
		if err := f("\n"); err != nil {
			return err
		}
	}
	if len(summary.TopModels) > 0 {
		if err := f("Top models\n"); err != nil {
			return err
		}
		for _, model := range summary.TopModels {
			if err := f("  %-42s %4d uses (%d sessions, %d pipeline steps)\n", truncate(model.Name, 42), model.Uses, model.Sessions, model.PipelineSteps); err != nil {
				return err
			}
		}
		if err := f("\n"); err != nil {
			return err
		}
	}
	if len(summary.UnderrepresentedModels) > 0 {
		if err := f("Underrepresented models (v1/models)\n"); err != nil {
			return err
		}
		for _, model := range summary.UnderrepresentedModels {
			if err := f("  %-42s %4d uses (%d sessions, %d pipeline steps)\n", truncate(model.Name, 42), model.Uses, model.Sessions, model.PipelineSteps); err != nil {
				return err
			}
		}
		if err := f("\n"); err != nil {
			return err
		}
	}
	if len(summary.Pipelines) > 0 {
		if err := f("Top pipelines\n"); err != nil {
			return err
		}
		limit := len(summary.Pipelines)
		if limit > 10 {
			limit = 10
		}
		for _, pipeline := range summary.Pipelines[:limit] {
			if err := f("  %-38s %4d sessions, %d errors, model %s\n", truncate(pipeline.Name, 38), pipeline.Count, pipeline.Errors, pipeline.Model); err != nil {
				return err
			}
		}
		if err := f("\n"); err != nil {
			return err
		}
	}
	if err := f("Artifacts\n"); err != nil {
		return err
	}
	for _, name := range sortedArtifactNames(summary.Artifacts.ByName) {
		if err := f("  %-30s %d\n", name, summary.Artifacts.ByName[name]); err != nil {
			return err
		}
	}
	return f("\nReconciliation\n  Artifact runs without sessions: %d\n  Sessions without artifact runs: %d\n", summary.Reconciliation.ArtifactRunsWithoutSessions, summary.Reconciliation.SessionsWithoutArtifactRuns)
}

func formatBytes(value int64) string {
	const mb = 1024 * 1024
	if value >= mb {
		return fmt.Sprintf("%.1f MB", float64(value)/mb)
	}
	if value >= 1024 {
		return fmt.Sprintf("%.1f KB", float64(value)/1024)
	}
	return fmt.Sprintf("%d B", value)
}

func formatCounts(values map[string]int) string {
	if len(values) == 0 {
		return "none"
	}
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		label := key
		if label == "" {
			label = "unknown"
		}
		parts = append(parts, fmt.Sprintf("%s %d", label, values[key]))
	}
	return strings.Join(parts, " · ")
}
func sortedArtifactNames(values map[string]int) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
func truncate(value string, max int) string {
	if len([]rune(value)) <= max {
		return value
	}
	return string([]rune(value)[:max-1]) + "…"
}
