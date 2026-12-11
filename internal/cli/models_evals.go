package cli

import (
	"fmt"
	"regexp"
	"strings"

	induction "github.com/mwiater/induction"
	"github.com/mwiater/induction/internal/evals"
	"github.com/mwiater/induction/internal/modelmanager"
	"github.com/spf13/cobra"
)

// newModelsEvalsCommand creates the opt-in network synchronization command.
func newModelsEvalsCommand(configPath *string) *cobra.Command {
	var modelID, repositoryID string
	var dryRun, debug, migrateOnly bool
	command := &cobra.Command{
		Use: "sync-evaluations", Short: "synchronize published model evaluations", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if migrateOnly {
				if modelID != "" || repositoryID != "" || dryRun {
					return fmt.Errorf("--migrate-only cannot be combined with --model, --repo, or --dry-run")
				}
				r, err := evals.Migrate(cmd.Context(), "data/evals/model_evals.json", nil)
				if err != nil {
					return err
				}
				_, err = fmt.Fprintf(cmd.OutOrStdout(), "Published evaluation registry schema %d: %d models, %d evaluations\n", r.SchemaVersion, len(r.Models), len(r.Evaluations))
				return err
			}
			if modelID != "" && repositoryID != "" {
				return fmt.Errorf("--model and --repo cannot be combined")
			}
			if repositoryID != "" && !validEvalRepositoryID.MatchString(repositoryID) {
				return fmt.Errorf("invalid Hugging Face repository ID %q; expected OWNER/NAME", repositoryID)
			}
			if cmd.Flags().Changed("model") && strings.TrimSpace(modelID) == "" {
				return fmt.Errorf("--model requires a local alias")
			}
			if cmd.Flags().Changed("repo") && strings.TrimSpace(repositoryID) == "" {
				return fmt.Errorf("--repo requires OWNER/NAME")
			}
			if repositoryID != "" && !dryRun {
				return fmt.Errorf("--repo requires --dry-run")
			}
			cfg, err := induction.LoadConfig(*configPath)
			if err != nil {
				return err
			}
			if err := requireHuggingFaceToken(cfg.ModelManager.HuggingFaceToken, *configPath); err != nil {
				return err
			}
			allowedFamilies, err := evals.ResolveBenchmarkFamilies(cfg.EvalsToInclude)
			if err != nil {
				return err
			}
			if len(allowedFamilies) > 0 {
				_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Evaluation allowlist: %s\n", strings.Join(evals.SortedBenchmarkFamilies(allowedFamilies), ", "))
			}
			hfClient, err := modelmanager.NewHFCLIClient(cfg.ModelManager.HuggingFaceToken)
			if err != nil {
				return err
			}
			if repositoryID != "" {
				refs, evaluations, edges, err := evals.InspectRepositoryWithOptions(cmd.Context(), hfClient, repositoryID, allowedFamilies)
				if err != nil {
					return err
				}
				_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Repository %s: %d evaluation records, %d declared parents\n", repositoryID, len(evaluations), len(edges))
				if debug {
					for _, ref := range refs {
						e := evaluations[ref.EvaluationID]
						_, _ = fmt.Fprintf(cmd.OutOrStdout(), "  source=%s locator=%s dataset=%s task=%s metric=%s value=%v id=%s\n", e.SourceType, e.SourceLocator, e.DatasetID, evalString(e.TaskID), evalString(e.MetricName), e.MetricValue, e.EvaluationID)
					}
				}
				return nil
			}
			path := "data/evals/model_evals.json"
			var modelRoots []string
			if root := strings.TrimSpace(cfg.ModelManager.ModelsPath); root != "" {
				modelRoots = append(modelRoots, root)
			}
			registry, err := evals.SyncWithOptions(cmd.Context(), cfg.Server, path, nil, hfClient, nil, func(p evals.Progress) {
				switch p.Stage {
				case "model_start":
					_, _ = fmt.Fprintf(cmd.OutOrStdout(), "[%d/%d] Checking %s\n", p.Processed+1, p.Total, p.ModelID)
				case "repository":
					_, _ = fmt.Fprintf(cmd.OutOrStdout(), "          Querying Hugging Face: %s\n", p.RepositoryID)
				case "repository_complete":
					if debug {
						_, _ = fmt.Fprintf(cmd.OutOrStdout(), "          %s: modern_api=%s accepted_metrics=%d", p.RepositoryID, p.SourceState, p.AcceptedMetrics)
						if p.Error != "" {
							_, _ = fmt.Fprintf(cmd.OutOrStdout(), " error=%s", p.Error)
						}
						_, _ = fmt.Fprintln(cmd.OutOrStdout())
					}
				case "model_complete":
					_, _ = fmt.Fprintf(cmd.OutOrStdout(), "[%d/%d] %s: %s, %d evaluation references", p.Processed, p.Total, p.ModelID, p.Status, p.EvaluationCount)
					if p.LineageDepth > 0 {
						_, _ = fmt.Fprintf(cmd.OutOrStdout(), ", ancestor depth %d", p.LineageDepth)
					}
					if p.DiscoveryStatus != "complete" {
						_, _ = fmt.Fprintf(cmd.OutOrStdout(), ", discovery %s", p.DiscoveryStatus)
					}
					if len(p.DiagnosticCodes) > 0 {
						_, _ = fmt.Fprintf(cmd.OutOrStdout(), " (%s)", strings.Join(p.DiagnosticCodes, ", "))
					}
					_, _ = fmt.Fprintln(cmd.OutOrStdout())
				}
			}, evals.SyncOptions{ModelID: modelID, DryRun: dryRun, AllowedFamilies: allowedFamilies}, modelRoots...)
			if err != nil {
				return err
			}
			verb := "synchronized"
			if dryRun {
				verb = "checked (dry run)"
			}
			partial := 0
			for _, model := range registry.Models {
				if model.Active && model.DiscoveryStatus != "complete" {
					partial++
				}
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "Published evaluations %s: %s (%d models, %d evaluations, %d with incomplete discovery)\n", verb, path, len(registry.Models), len(registry.Evaluations), partial)
			if err != nil {
				return err
			}
			if partial > 0 {
				return fmt.Errorf("evaluation discovery incomplete for %d active models; known scores were retained", partial)
			}
			return nil
		},
	}
	command.Flags().StringVar(&modelID, "model", "", "check one exact local model alias")
	command.Flags().StringVar(&repositoryID, "repo", "", "check one Hugging Face repository")
	command.Flags().BoolVar(&dryRun, "dry-run", false, "check without writing the registry")
	command.Flags().BoolVar(&debug, "debug", false, "print normalized repository evaluation records")
	command.Flags().BoolVar(&migrateOnly, "migrate-only", false, "migrate the local registry to the current schema without network access")
	return command
}

var validEvalRepositoryID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*/[A-Za-z0-9][A-Za-z0-9._-]*$`)

func evalString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
