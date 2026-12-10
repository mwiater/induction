// Package cli defines Induction's command-line interface.
package cli

import (
	"fmt"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"

	induction "github.com/mwiater/induction"
	"github.com/mwiater/induction/internal/challenges"
	"github.com/mwiater/induction/internal/playground"
	"github.com/spf13/cobra"
)

const (
	// siaQuestionsPath identifies a fixed value used internally by this package.
	siaQuestionsPath = "data/sia/shuffle_questions_320.jsonl"
	// siaOutputPath identifies a fixed value used internally by this package.
	siaOutputPath = "data/dashboard/sia.json"
)

// newRunCommand contains beta and experimental workflows that are not part of
// the normal inference command surface.
func newRunCommand(configPath *string) *cobra.Command {
	run := &cobra.Command{
		Use:   "run",
		Short: "run an experimental workflow",
		Args:  cobra.NoArgs,
	}
	run.AddCommand(newSIARunCommand(configPath))
	run.AddCommand(newPlaygroundRunCommand(configPath))
	run.AddCommand(newChallengesRunCommand(configPath))
	return run
}

func newChallengesRunCommand(configPath *string) *cobra.Command {
	var challengeConfig, models, host string
	var port int
	var noOpen bool
	command := &cobra.Command{Use: "challenges", Short: "run a YAML-defined challenge", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		c, err := challenges.Load(challengeConfig)
		if err != nil {
			return err
		}
		appCfg, err := induction.LoadConfig(*configPath)
		if err != nil {
			return err
		}
		if strings.TrimSpace(appCfg.Server) == "" {
			return fmt.Errorf("induction.yaml server is required for challenges")
		}
		if models != "" {
			ids := strings.Split(models, ",")
			if len(ids) != 2 {
				return fmt.Errorf("--models requires exactly two comma-separated challenger model IDs")
			}
			c.Models[0].ChallengerModel = strings.TrimSpace(ids[0])
			c.Models[1].ChallengerModel = strings.TrimSpace(ids[1])
		}
		server, err := challenges.NewServer(challenges.ServerOptions{Config: c, Endpoint: appCfg.Server})
		if err != nil {
			return err
		}
		ctx, stop := signal.NotifyContext(cmd.Context(), syscall.SIGINT, syscall.SIGTERM)
		defer stop()
		if !cmd.Flags().Changed("host") {
			host = c.Server.Host
		}
		if !cmd.Flags().Changed("port") {
			port = c.Server.Port
		}
		if host == "" {
			host = "127.0.0.1"
		}
		if port == 0 {
			port = 8090
		}
		if noOpen || c.Server.NoOpen {
			_, _ = fmt.Fprintln(cmd.OutOrStdout(), "Open the URL in a browser to start the challenge.")
		}
		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Challenge server listening at http://%s:%d\n", host, port)
		return server.ListenAndServe(ctx, host, port)
	}}
	command.Flags().StringVar(&challengeConfig, "challenge-config", "challenges/induction-challenge-reactor.yaml", "challenge YAML configuration")
	command.Flags().StringVar(&models, "models", "", "comma-separated model IDs; defaults to the two IDs in the challenge YAML")
	command.Flags().StringVar(&host, "host", "", "HTTP bind address (defaults to challenge server.host)")
	command.Flags().IntVar(&port, "port", 0, "HTTP port (defaults to challenge server.port)")
	command.Flags().BoolVar(&noOpen, "no-open", false, "do not open a browser automatically")
	fleet := &cobra.Command{Use: "fleet", Short: "run all configured challenger models across common seeds", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		c, err := challenges.Load(challengeConfig)
		if err != nil {
			return err
		}
		app, err := induction.LoadConfig(*configPath)
		if err != nil {
			return err
		}
		out, err := challenges.RunFleet(cmd.Context(), c, func(m challenges.ModelSpec) challenges.Decider {
			endpoint := app.Server
			if m.ChallengerEndpoint != "" {
				endpoint = m.ChallengerEndpoint
			}
			helperEndpoint := app.Server
			if m.DecisionEndpoint != "" {
				helperEndpoint = m.DecisionEndpoint
			}
			var responseFormat *induction.ResponseFormat
			if c.Inference.ChallengerResponseFormat != "" {
				responseFormat = &induction.ResponseFormat{Type: c.Inference.ChallengerResponseFormat, JSONSchema: c.Inference.ChallengerJSONSchema}
			}
			return challenges.ClientDecider{Client: induction.NewClient(cmd.Context(), endpoint, induction.WithMaxModels(1)), Model: m.ChallengerModel, Retries: 1, HelperClient: induction.NewClient(cmd.Context(), helperEndpoint, induction.WithMaxModels(1)), HelperModel: m.DecisionModel, ResponseFormat: responseFormat, JSONSchema: c.Inference.ChallengerJSONSchema}
		})
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "fleet run=%s artifacts=%s\n", out.RunID, out.ArtifactRoot)
		for _, r := range out.Rankings {
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "%s points=%.3f mean_score=%.6f survival=%.1f%%\n", r.Model, r.Points, r.MeanScore, 100*r.SurvivalRate)
		}
		return nil
	}}
	replay := &cobra.Command{Use: "replay", Short: "inspect a recorded challenge replay", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		path, _ := cmd.Flags().GetString("run")
		r, err := challenges.LoadReplay(path)
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "replay=%s frames=%d\n", r.TrialID, len(r.Frames))
		return nil
	}}
	replay.Flags().String("run", "", "path to trials/<model-hash>/<seed>/rounds.jsonl")
	_ = replay.MarkFlagRequired("run")
	command.AddCommand(fleet, replay)
	return command
}

func newPlaygroundRunCommand(configPath *string) *cobra.Command {
	var playgroundConfig, challenge, host string
	var port int
	var noOpen bool
	command := &cobra.Command{Use: "playground", Short: "run a browser cooperative challenge", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			pg, err := playground.LoadPlaygroundConfig(playgroundConfig)
			if err != nil {
				return err
			}
			cfg := &playground.Config{Version: pg.Version, DefaultChallenge: pg.Challenge, Challenges: pg.Challenges}
			if challenge == "" {
				challenge = pg.Challenge
			}
			if challenge != "" {
				found := false
				for _, c := range cfg.Challenges {
					if c.ID == challenge {
						cfg.DefaultChallenge = challenge
						found = true
					}
				}
				if !found {
					return fmt.Errorf("unknown playground challenge %q", challenge)
				}
			}
			backendPath := pg.BackendConfig
			if backendPath == "" {
				backendPath = *configPath
			}
			appCfg, err := induction.LoadConfig(backendPath)
			if err != nil {
				return err
			}
			server, err := playground.NewServer(playground.ServerOptions{Config: cfg, Endpoint: appCfg.Server, Models: pg.Models, Inference: pg.Inference, PercentCommunicationChance: pg.PercentCommunicationChance, MaxModels: appCfg.MaxModels})
			if err != nil {
				return err
			}
			ctx, stop := signal.NotifyContext(cmd.Context(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()
			if !cmd.Flags().Changed("host") {
				host = pg.Server.Host
			}
			if host == "" {
				host = "0.0.0.0"
			}
			if !cmd.Flags().Changed("port") {
				port = pg.Server.Port
			}
			url := fmt.Sprintf("http://%s:%d", host, port)
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Playground listening at %s\n", url)
			if noOpen {
				_, _ = fmt.Fprintln(cmd.OutOrStdout(), "Open the URL in a browser to start.")
			}
			return server.ListenAndServe(ctx, host, port)
		},
	}
	command.Flags().StringVar(&playgroundConfig, "playground-config", "playgrounds/induction-playground-01.yaml", "playground orchestration YAML configuration")
	command.Flags().StringVar(&challenge, "challenge", "", "challenge ID")
	command.Flags().StringVar(&host, "host", "0.0.0.0", "HTTP bind address")
	command.Flags().IntVar(&port, "port", 8090, "HTTP port (0 chooses an ephemeral port)")
	command.Flags().BoolVar(&noOpen, "no-open", false, "do not attempt to open a browser")
	return command
}

// newSIARunCommand performs the internal operation described by its signature.
func newSIARunCommand(configPath *string) *cobra.Command {
	return &cobra.Command{
		Use:   "sia",
		Short: "run the beta shuffle-invariance evaluation",
		Long:  "Run the beta shuffle-invariance assessment (SIA) against every model exposed by the configured llama.cpp server.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := induction.LoadConfig(*configPath)
			if err != nil {
				return err
			}
			if strings.TrimSpace(cfg.Server) == "" {
				return fmt.Errorf("induction.yaml server is required for SIA")
			}
			args := siaCommandArgs(cfg.Server)
			process := exec.CommandContext(cmd.Context(), "go", args...)
			process.Stdout = cmd.OutOrStdout()
			process.Stderr = cmd.ErrOrStderr()
			if err := process.Run(); err != nil {
				if ctxErr := cmd.Context().Err(); ctxErr != nil {
					return ctxErr
				}
				return fmt.Errorf("run SIA evaluator: %w", err)
			}
			return nil
		},
	}
}

// siaCommandArgs performs the internal operation described by its signature.
func siaCommandArgs(server string) []string {
	return []string{
		"run", "./internal/sia/eval.go",
		"--url", server,
		"--questions", siaQuestionsPath,
		"--models-all",
		"--nprobs", "100",
		"--out", siaOutputPath,
		"--resume",
		"--resume-from", ".sandbox/shuffle-results.json",
	}
}
