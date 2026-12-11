package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	induction "github.com/mwiater/induction"
	"github.com/spf13/cobra"
)

type runAllModel struct {
	id       string
	decision bool
	vision   bool
}

func newPipelineRunAllCommand(configPath *string) *cobra.Command {
	var modelIDs, decisionModelIDs, pipelineFilters []string
	var allModels, dryRun bool

	command := &cobra.Command{
		Use:   "run-all",
		Short: "run applicable pipelines against selected models",
		Long:  "Run root-level pipelines against selected generation models, automatically pairing decision pipelines with decision-capable models and skipping incompatible vision pipelines.",
		Example: `  induction pipelines run-all --all-models
  induction pipelines run-all --model model-a --model model-b
  induction pipelines run-all --all-models --pipeline pipeline.image-text-01 --dry-run`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			store, _ := cmd.Flags().GetString("store")
			if store != "local" {
				return fmt.Errorf("pipelines run-all operates on local root-level pipelines; omit --store or use --store local")
			}
			if allModels && len(modelIDs) > 0 {
				return fmt.Errorf("--all-models cannot be combined with --model")
			}
			if !allModels && len(modelIDs) == 0 {
				return fmt.Errorf("provide --model at least once or use --all-models")
			}
			cfg, err := induction.LoadConfig(*configPath)
			if err != nil {
				return err
			}
			catalog, err := induction.NewClient(cmd.Context(), cfg.Server).ListModelCatalog(cmd.Context())
			if err != nil {
				return fmt.Errorf("fetch model catalog: %w", err)
			}
			modelsByID := make(map[string]runAllModel, len(catalog))
			for _, entry := range catalog {
				modelsByID[entry.ID] = runAllModel{
					id:       entry.ID,
					decision: containsFold(entry.OutputModes, "decisions"),
					vision:   containsFold(entry.InputModes, "image"),
				}
			}

			generators, err := selectRunAllModels(modelIDs, allModels, modelsByID, false)
			if err != nil {
				return err
			}
			var decisions []runAllModel
			if len(decisionModelIDs) > 0 {
				decisions, err = selectRunAllModels(decisionModelIDs, false, modelsByID, true)
				if err != nil {
					return err
				}
			} else {
				decisions = catalogModels(modelsByID, true)
			}
			pipelines, err := selectRunAllPipelines(pipelineFilters)
			if err != nil {
				return err
			}

			failed, attempted, skipped, decisionPipelines := 0, 0, 0, 0
			for _, pipelinePath := range pipelines {
				pipeline, loadErr := induction.LoadPipelineWithConfig(pipelinePath, cfg)
				if loadErr != nil {
					return fmt.Errorf("load pipeline %q: %w", pipelinePath, loadErr)
				}
				isDecision := pipelineHasDecisions(pipeline)
				isVision := pipelineHasVisionInputs(pipeline)
				if isDecision {
					decisionPipelines++
				}
				for _, generator := range generators {
					if isVision && !generator.vision {
						fmt.Fprintf(cmd.OutOrStdout(), "=== Skipping %s for non-vision model %s ===\n", pipelinePath, generator.id)
						skipped++
						continue
					}
					if !isDecision {
						if dryRun {
							fmt.Fprintf(cmd.OutOrStdout(), "=== Would run %s with %s ===\n", pipelinePath, generator.id)
							continue
						}
						attempted++
						if err := runAllPipeline(cmd, *configPath, pipelinePath, generator.id, ""); err != nil {
							fmt.Fprintf(cmd.ErrOrStderr(), "FAILED: %s [%s]: %v\n", pipelinePath, generator.id, err)
							failed++
						}
						continue
					}
					if len(decisions) == 0 {
						fmt.Fprintf(cmd.ErrOrStderr(), "=== Skipping %s: no decision-capable models found ===\n", pipelinePath)
						failed++
						continue
					}
					for _, decision := range decisions {
						if isVision && !decision.vision {
							fmt.Fprintf(cmd.OutOrStdout(), "=== Skipping %s for non-vision decision model %s ===\n", pipelinePath, decision.id)
							skipped++
							continue
						}
						if dryRun {
							fmt.Fprintf(cmd.OutOrStdout(), "=== Would run %s with generation=%s decision=%s ===\n", pipelinePath, generator.id, decision.id)
							continue
						}
						attempted++
						if err := runAllPipeline(cmd, *configPath, pipelinePath, generator.id, decision.id); err != nil {
							fmt.Fprintf(cmd.ErrOrStderr(), "FAILED: %s [generation=%s decision=%s]: %v\n", pipelinePath, generator.id, decision.id, err)
							failed++
						}
					}
				}
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Autorun summary: attempted=%d skipped=%d generation_models=%d decision_models=%d pipelines=%d decision_pipelines=%d\n", attempted, skipped, len(generators), len(decisions), len(pipelines), decisionPipelines)
			if dryRun {
				return nil
			}
			if failed > 0 {
				return fmt.Errorf("%d pipeline run(s) failed", failed)
			}
			fmt.Fprintln(cmd.OutOrStdout(), "All applicable pipelines completed successfully.")
			return nil
		},
	}
	command.Flags().StringArrayVar(&modelIDs, "model", nil, "generation model ID; repeatable")
	command.Flags().StringArrayVar(&decisionModelIDs, "decision-model", nil, "decision-capable model ID; repeatable")
	command.Flags().StringArrayVar(&pipelineFilters, "pipeline", nil, "pipeline name or path to run; repeatable")
	command.Flags().BoolVar(&allModels, "all-models", false, "discover all models from the inference server")
	command.Flags().BoolVar(&dryRun, "dry-run", false, "show applicable runs without executing them")
	return command
}

func runAllPipeline(cmd *cobra.Command, configPath, pipelinePath, model, decisionModel string) error {
	flags := inferenceFlags{config: configPath, pipeline: pipelinePath, pipelineModel: model, pipelineDecisionModel: decisionModel}
	return runInference(cmd.Context(), flags, cmd.InOrStdin(), cmd.OutOrStdout())
}

func selectRunAllModels(requested []string, all bool, catalog map[string]runAllModel, decisionOnly bool) ([]runAllModel, error) {
	if all {
		return catalogModels(catalog, decisionOnly), nil
	}
	result := make([]runAllModel, 0, len(requested))
	seen := make(map[string]bool)
	for _, id := range requested {
		model, ok := catalog[id]
		if !ok {
			return nil, fmt.Errorf("model %q was not found in the inference server catalog", id)
		}
		if decisionOnly && !model.decision {
			return nil, fmt.Errorf("model %q is not decision-capable", id)
		}
		if !seen[id] {
			result = append(result, model)
			seen[id] = true
		}
	}
	if len(result) == 0 {
		kind := "generation"
		if decisionOnly {
			kind = "decision-capable"
		}
		return nil, fmt.Errorf("no %s models selected", kind)
	}
	return result, nil
}

func catalogModels(catalog map[string]runAllModel, decisionOnly bool) []runAllModel {
	result := make([]runAllModel, 0)
	for _, model := range catalog {
		if model.decision == decisionOnly {
			result = append(result, model)
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].id < result[j].id })
	return result
}

func containsFold(values []string, wanted string) bool {
	for _, value := range values {
		if strings.EqualFold(strings.TrimSpace(value), wanted) {
			return true
		}
	}
	return false
}

func pipelineHasDecisions(pipeline *induction.Pipeline) bool {
	for _, step := range pipeline.Steps {
		if step.Decision != nil || step.Classification != nil {
			return true
		}
	}
	return false
}

func pipelineHasVisionInputs(pipeline *induction.Pipeline) bool {
	if pipeline.Inputs != nil && len(pipeline.Inputs.Images) > 0 {
		return true
	}
	for _, step := range pipeline.Steps {
		if strings.TrimSpace(step.Image) != "" {
			return true
		}
	}
	return false
}

func selectRunAllPipelines(filters []string) ([]string, error) {
	entries, err := os.ReadDir("pipelines")
	if err != nil {
		return nil, fmt.Errorf("read pipelines directory: %w", err)
	}
	available := make(map[string]string)
	for _, entry := range entries {
		if entry.IsDir() || (filepath.Ext(entry.Name()) != ".yaml" && filepath.Ext(entry.Name()) != ".yml") {
			continue
		}
		path := filepath.Join("pipelines", entry.Name())
		available[entry.Name()] = path
		available[strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))] = path
	}
	if len(filters) == 0 {
		paths := make([]string, 0, len(available))
		seen := make(map[string]bool)
		for name, path := range available {
			if strings.Contains(name, ".") && !seen[path] {
				paths = append(paths, path)
				seen[path] = true
			}
		}
		sort.Strings(paths)
		return paths, nil
	}
	paths := make([]string, 0, len(filters))
	seen := make(map[string]bool)
	for _, filter := range filters {
		candidate := filter
		if path, ok := available[candidate]; ok {
			candidate = path
		} else if path, ok := available[filepath.Base(candidate)]; ok {
			candidate = path
		} else if path, ok := available[strings.TrimSuffix(filepath.Base(candidate), filepath.Ext(candidate))]; ok {
			candidate = path
		} else {
			return nil, fmt.Errorf("pipeline %q was not found in pipelines/", filter)
		}
		if !seen[candidate] {
			paths = append(paths, candidate)
			seen[candidate] = true
		}
	}
	return paths, nil
}
