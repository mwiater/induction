package cli

import (
	"encoding/json"
	"fmt"

	induction "github.com/mwiater/induction"
	"github.com/spf13/cobra"
)

func newModelsFitCommand() *cobra.Command {
	var sessionsDirectory, outputPath string
	var objective string
	var minObservations int
	var outputJSON bool
	var quiet bool
	cmd := &cobra.Command{
		Use:   "fit-models",
		Short: "build a historical model-fit index from persisted sessions",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			progress := func(event induction.ModelFitProgress) {
				if quiet {
					return
				}
				if event.Total > 0 {
					fmt.Fprintf(cmd.ErrOrStderr(), "[models fit] %s %d/%d: %s\n", event.Phase, event.Current, event.Total, event.Message)
					return
				}
				fmt.Fprintf(cmd.ErrOrStderr(), "[models fit] %s: %s\n", event.Phase, event.Message)
			}
			fit, err := induction.BuildModelFit(induction.ModelFitOptions{SessionsDirectory: sessionsDirectory, OutputPath: outputPath, Objective: objective, MinObservations: minObservations, Progress: progress})
			if err != nil {
				return err
			}
			if outputJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(fit)
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "Model-fit index written to %s (%d shapes, %d successful snapshots, %d failed snapshots).\n", outputPath, len(fit.Shapes), fit.Statistics.SuccessfulSnapshots, fit.Statistics.FailedSnapshots)
			return err
		},
	}
	cmd.Flags().StringVar(&sessionsDirectory, "sessions-dir", ".sessions", "directory containing persisted session JSON files")
	cmd.Flags().StringVar(&outputPath, "output", "data/.local/models/modelsFit.json", "output model-fit JSON path")
	cmd.Flags().StringVar(&objective, "objective", "balanced", "ranking objective: balanced, reliability, latency, or throughput")
	cmd.Flags().IntVar(&minObservations, "min-observations", 5, "minimum successful observations for a candidate to be marked recommended")
	cmd.Flags().BoolVar(&outputJSON, "json", false, "write the generated index to stdout as JSON")
	cmd.Flags().BoolVar(&quiet, "quiet", false, "suppress progress output")
	return cmd
}
