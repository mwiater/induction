package cli

import (
	"encoding/json"
	"fmt"

	induction "github.com/mwiater/induction"
	"github.com/spf13/cobra"
)

func newChainCommand() *cobra.Command {
	var resumeID, inspectID string
	var validate, list, nonInteractive bool
	command := &cobra.Command{Use: "chain [DEFINITION]", Short: "run and inspect pipeline chains", Args: cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			flagActions := 0
			if resumeID != "" {
				flagActions++
			}
			if inspectID != "" {
				flagActions++
			}
			if validate {
				flagActions++
			}
			if list {
				flagActions++
			}
			if flagActions > 1 || (flagActions == 0 && len(args) != 1) || (flagActions > 0 && ((validate && len(args) != 1) || (!validate && len(args) != 0))) {
				return fmt.Errorf("exactly one chain action is required")
			}
			if nonInteractive && (validate || list || inspectID != "") {
				return fmt.Errorf("--non-interactive applies only to chain execution")
			}
			switch {
			case validate:
				if len(args) != 1 {
					return fmt.Errorf("chain --validate requires one definition path")
				}
				c, err := induction.LoadChain(args[0])
				if err != nil {
					return err
				}
				out := cmd.OutOrStdout()
				overflow := "error"
				if c.Context != nil && c.Context.Overflow != "" {
					overflow = string(c.Context.Overflow)
				}
				_, _ = fmt.Fprintf(out, "name: %s\noverflow: %s\n", c.Name, overflow)
				for i, p := range c.Pipelines {
					_, _ = fmt.Fprintf(out, "stage %d: %s (inherit: %s)\n", i+1, p.Pipeline, p.Inherit)
				}
				return nil
			case list:
				ms, err := induction.ListChainManifests(".chain-executions")
				if err != nil {
					return err
				}
				for _, m := range ms {
					_, _ = fmt.Fprintf(cmd.OutOrStdout(), "%s\t%s\t%s\t%d/%d\t%s\n", m.ID, m.Name, m.Status, completedStages(m), len(m.Stages), m.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z"))
				}
				return nil
			case inspectID != "":
				ms, err := induction.ListChainManifests(".chain-executions")
				if err != nil {
					return err
				}
				for _, m := range ms {
					if m.ID == inspectID {
						b, _ := json.MarshalIndent(m, "", "  ")
						_, _ = cmd.OutOrStdout().Write(append(b, '\n'))
						return nil
					}
				}
				return fmt.Errorf("chain %q not found", inspectID)
			case resumeID != "":
				m, err := induction.RunChainResumeByID(cmd.Context(), resumeID, chainRunOptions(cmd))
				if err != nil {
					return err
				}
				_, _ = fmt.Fprintf(cmd.OutOrStdout(), "chain %s completed; final session %s\n", m.ID, m.FinalSessionID)
				return nil
			default:
				if len(args) != 1 {
					return fmt.Errorf("chain execution requires one definition path")
				}
				m, err := induction.RunChain(cmd.Context(), args[0], chainRunOptions(cmd))
				if err != nil {
					return err
				}
				_, _ = fmt.Fprintf(cmd.OutOrStdout(), "chain %s completed; final session %s\n", m.ID, m.FinalSessionID)
				return nil
			}
		},
	}
	command.Flags().StringVar(&resumeID, "resume", "", "resume a chain by ID")
	command.Flags().StringVar(&inspectID, "inspect", "", "inspect a chain by ID")
	command.Flags().BoolVar(&validate, "validate", false, "validate a chain without inference")
	command.Flags().BoolVar(&list, "list", false, "list chain executions")
	command.Flags().BoolVar(&nonInteractive, "non-interactive", false, "run without the interactive UI")
	return command
}

func chainRunOptions(cmd *cobra.Command) induction.ChainRunOptions {
	return induction.ChainRunOptions{Output: cmd.OutOrStdout(), Progress: cmd.ErrOrStderr(), Emit: func(event induction.ChainEvent) {
		if event.Stage > 0 {
			_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "chain %s stage %d: %s\n", event.ChainID, event.Stage, event.Type)
		} else {
			_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "chain %s: %s\n", event.ChainID, event.Type)
		}
	}}
}

func completedStages(m induction.ChainManifest) int {
	n := 0
	for _, s := range m.Stages {
		if s.Status == "completed" {
			n++
		}
	}
	return n
}
