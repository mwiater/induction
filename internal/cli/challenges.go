package cli

import (
	"fmt"

	"github.com/mwiater/induction/internal/challenges"
	"github.com/spf13/cobra"
)

func newChallengesCommand() *cobra.Command {
	var config string
	root := &cobra.Command{Use: "challenges", Short: "validate and run YAML-defined challenges"}
	validate := &cobra.Command{Use: "validate", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		c, err := challenges.Load(config)
		if err != nil {
			return err
		}
		_, err = challenges.New(c)
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "valid challenge %q (%d rounds, %d actions)\n", c.Metadata.ID, c.Simulation.Rounds, len(c.Actions))
		return nil
	}}
	validate.Flags().StringVar(&config, "config", "challenges/induction-challenge-reactor.yaml", "challenge YAML configuration")
	root.AddCommand(validate)
	return root
}
