package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	induction "github.com/mwiater/induction"
	"github.com/mwiater/induction/internal/pipelinegen"
	"github.com/spf13/cobra"
)

type pipelineResolveReport struct {
	Template string                `json:"template"`
	Output   string                `json:"output,omitempty"`
	DryRun   bool                  `json:"dry_run"`
	Steps    []pipelineResolveStep `json:"steps"`
}

type pipelineResolveStep struct {
	Step          string  `json:"step"`
	OriginalModel string  `json:"original_model"`
	ResolvedModel string  `json:"resolved_model,omitempty"`
	Status        string  `json:"status"`
	Reason        string  `json:"reason"`
	ShapeKey      string  `json:"shape_key,omitempty"`
	Score         float64 `json:"score,omitempty"`
	Observations  int     `json:"observations,omitempty"`
	Recommended   bool    `json:"recommended"`
	ShapeMatch    string  `json:"shape_match,omitempty"`
}

type pipelineFitFile struct {
	Shapes []induction.ModelFitShape `json:"shapes"`
}

func newPipelineResolveCommand(configPath *string) *cobra.Command {
	var output, fitPath string
	var inputDir, outputDir string
	var dryRun, outputJSON, force, strict bool
	var objective string
	command := &cobra.Command{
		Use:   "resolve TEMPLATE",
		Short: "resolve pipeline step models against the local fleet",
		Args: func(cmd *cobra.Command, args []string) error {
			if inputDir != "" && len(args) != 0 {
				return fmt.Errorf("TEMPLATE cannot be combined with --input-dir")
			}
			if inputDir == "" && len(args) != 1 {
				return fmt.Errorf("exactly one TEMPLATE is required")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := induction.LoadConfig(*configPath)
			if err != nil {
				return err
			}
			client := induction.NewClient(cmd.Context(), cfg.Server)
			catalog, err := client.ListModelCatalog(cmd.Context())
			if err != nil {
				return fmt.Errorf("fetch local model catalog: %w", err)
			}
			fit, err := loadPipelineFit(fitPath)
			if err != nil {
				return err
			}
			paths, err := resolvePipelinePaths(args, inputDir)
			if err != nil {
				return err
			}
			if outputDir == "" {
				outputDir = "pipelines"
			}
			for _, template := range paths {
				resolvedOutput := output
				if len(paths) > 1 || resolvedOutput == "" {
					resolvedOutput = filepath.Join(outputDir, filepath.Base(template))
				}
				report, pipeline, err := resolvePipeline(template, resolvedOutput, fit, catalog, objective, dryRun, strict)
				if err != nil {
					return err
				}
				if outputJSON {
					if err := json.NewEncoder(cmd.OutOrStdout()).Encode(report); err != nil {
						return err
					}
				} else if err := printPipelineResolveReport(cmd.OutOrStdout(), report); err != nil {
					return err
				}
				if !dryRun {
					if err := pipelinegen.WritePipeline(resolvedOutput, pipeline, force); err != nil {
						return err
					}
					if !outputJSON {
						if _, err := fmt.Fprintf(cmd.OutOrStdout(), "Resolved pipeline written to %s.\n", resolvedOutput); err != nil {
							return err
						}
					}
				}
			}
			return nil
		},
	}
	command.Flags().StringVar(&output, "output", "", "output pipeline YAML path")
	command.Flags().StringVar(&inputDir, "input-dir", "", "resolve every YAML template in a directory")
	command.Flags().StringVar(&outputDir, "output-dir", "pipelines", "directory for resolved pipelines")
	command.Flags().StringVar(&fitPath, "fit", "data/.local/models/modelsFit.json", "model-fit JSON path")
	command.Flags().StringVar(&objective, "objective", "balanced", "fit objective: balanced, reliability, latency, or throughput")
	command.Flags().BoolVar(&dryRun, "dry-run", false, "report resolutions without writing pipelines")
	command.Flags().BoolVar(&outputJSON, "json", false, "write resolution report as JSON")
	command.Flags().BoolVar(&force, "force", false, "overwrite existing output pipelines")
	command.Flags().BoolVar(&strict, "strict", false, "fail when a step has no recommended historical fit")
	return command
}

func loadPipelineFit(path string) (*pipelineFitFile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read model-fit file: %w", err)
	}
	var fit pipelineFitFile
	if err := json.Unmarshal(data, &fit); err != nil {
		return nil, fmt.Errorf("decode model-fit file: %w", err)
	}
	return &fit, nil
}

func resolvePipelinePaths(args []string, inputDir string) ([]string, error) {
	if inputDir == "" {
		return []string{args[0]}, nil
	}
	paths, err := filepath.Glob(filepath.Join(inputDir, "*.yaml"))
	if err != nil {
		return nil, fmt.Errorf("find pipeline templates: %w", err)
	}
	sort.Strings(paths)
	if len(paths) == 0 {
		return nil, fmt.Errorf("no YAML pipeline templates found in %q", inputDir)
	}
	return paths, nil
}

func resolvePipeline(template, output string, fit *pipelineFitFile, catalog []induction.ModelCatalogEntry, objective string, dryRun, strict bool) (*pipelineResolveReport, *induction.Pipeline, error) {
	pipeline, err := induction.LoadPipeline(template)
	if err != nil {
		return nil, nil, err
	}
	report := &pipelineResolveReport{Template: template, Output: output, DryRun: dryRun, Steps: make([]pipelineResolveStep, 0, len(pipeline.Steps))}
	local := make(map[string]induction.ModelCatalogEntry, len(catalog))
	for _, model := range catalog {
		local[model.ID] = model
	}
	for i := range pipeline.Steps {
		step := &pipeline.Steps[i]
		item := pipelineResolveStep{Step: step.Name, OriginalModel: step.Model}
		if _, ok := local[step.Model]; ok {
			item.ResolvedModel, item.Status, item.Reason = step.Model, "preserved", "model is available in the local fleet"
			report.Steps = append(report.Steps, item)
			continue
		}
		choice := choosePipelineModel(*step, fit.Shapes, catalog, objective)
		if choice == nil {
			item.Status, item.Reason = "unresolved", "no compatible local model has historical fit data"
			report.Steps = append(report.Steps, item)
			if strict {
				return report, nil, fmt.Errorf("step %q: %s", step.Name, item.Reason)
			}
			continue
		}
		item.ResolvedModel, item.Status, item.Reason = choice.model, "resolved", choice.reason
		item.ShapeKey, item.Score, item.Observations, item.Recommended, item.ShapeMatch = choice.shapeKey, choice.score, choice.observations, choice.recommended, choice.shapeMatch
		if strict && !choice.recommended {
			return report, nil, fmt.Errorf("step %q: best fit %q lacks recommended evidence", step.Name, choice.model)
		}
		step.Model = choice.model
		report.Steps = append(report.Steps, item)
	}
	if strict {
		for _, item := range report.Steps {
			if item.Status == "unresolved" {
				return report, nil, fmt.Errorf("step %q is unresolved", item.Step)
			}
		}
	}
	makePipelinePathsRelative(pipeline, template, output)
	return report, pipeline, nil
}

type pipelineModelChoice struct {
	model, reason, shapeKey, shapeMatch string
	score                               float64
	observations                        int
	recommended                         bool
}

func choosePipelineModel(step induction.PipelineStep, shapes []induction.ModelFitShape, catalog []induction.ModelCatalogEntry, objective string) *pipelineModelChoice {
	wantedInput, wantedOutput := pipelineStepShapeTypes(step)
	wantedTools := "none"
	if step.UseMCP {
		wantedTools = "mcp"
	}
	wantedAttachment := 0
	if step.Image != "" || step.Document != "" {
		wantedAttachment = 1
	}
	wantedPrompt := pipelineStepPromptBucket(step)
	var best *pipelineModelChoice
	for _, model := range catalog {
		if !pipelineStepCompatible(step, model) {
			continue
		}
		for _, shape := range shapes {
			if shape.InputType != wantedInput || shape.OutputType != wantedOutput {
				continue
			}
			candidate := fitCandidateForModel(shape, model.ID)
			if candidate == nil {
				continue
			}
			match, similarity := shapeMatch(shape, wantedTools, wantedAttachment, wantedPrompt)
			if match == "incompatible" {
				continue
			}
			score := resolutionCandidateScore(*candidate, objective) * (.75 + .25*similarity)
			choice := &pipelineModelChoice{model: model.ID, reason: "selected compatible local model from historical fit", shapeKey: shape.ShapeKey, shapeMatch: match, score: score, observations: candidate.SuccessfulRuns, recommended: candidate.Recommended}
			if best == nil || choice.score > best.score {
				best = choice
			}
		}
	}
	_ = objective // the fit file already contains scores generated for its objective.
	return best
}

func fitCandidateForModel(shape induction.ModelFitShape, id string) *induction.ModelFitCandidate {
	for i := range shape.Models {
		if shape.Models[i].Model == id {
			return &shape.Models[i]
		}
	}
	return nil
}

func pipelineStepShapeTypes(step induction.PipelineStep) (string, string) {
	input := "text"
	if step.Image != "" {
		input = "vision"
	} else if step.Document != "" {
		input = "document"
	}
	output := "text"
	if step.Classification != nil {
		output = "classification"
	} else if step.ResponseFormat != nil {
		output = strings.ToLower(step.ResponseFormat.Type)
		if output == "json_object" {
			output = "json"
		}
	} else if step.Output != nil && strings.EqualFold(step.Output.Type, "json") {
		output = "json"
	} else if step.JSONSchema != nil {
		output = "json_schema"
	}
	return input, output
}

func pipelineStepCompatible(step induction.PipelineStep, model induction.ModelCatalogEntry) bool {
	input, output := pipelineStepShapeTypes(step)
	has := func(values []string, wanted ...string) bool {
		if len(values) == 0 {
			return true
		}
		for _, value := range values {
			for _, target := range wanted {
				if strings.EqualFold(value, target) {
					return true
				}
			}
		}
		return false
	}
	if input == "vision" && !(model.Capabilities.ImageInput || has(model.InputModes, "image", "vision")) {
		return false
	}
	if input == "audio" && !(model.Capabilities.AudioInput || has(model.InputModes, "audio")) {
		return false
	}
	if output == "classification" && !has(model.OutputModes, "decisions", "classification") {
		return false
	}
	return true
}

func shapeMatch(shape induction.ModelFitShape, tools string, attachments int, prompt string) (string, float64) {
	if shape.ToolMode == tools && shape.AttachmentCount == attachments && shape.PromptSize == prompt {
		return "exact", 1
	}
	if tools == "none" && shape.ToolMode != "none" && shape.AttachmentCount == attachments {
		return "compatible-tool-fallback", .7
	}
	if shape.AttachmentCount == attachments {
		return "compatible-shape-fallback", .5
	}
	return "incompatible", 0
}

func promptBucket(size int) string {
	if size <= 1000 {
		return "small"
	}
	if size <= 10000 {
		return "medium"
	}
	return "large"
}

func pipelineStepPromptBucket(step induction.PipelineStep) string {
	size := len(step.SystemPrompt) + len(step.UserPrompt)
	for _, path := range []string{step.Image, step.Document} {
		if path == "" || induction.IsRemoteSource(path) {
			continue
		}
		if info, err := os.Stat(path); err == nil {
			size += int(info.Size())
		}
	}
	return promptBucket(size)
}

func resolutionCandidateScore(candidate induction.ModelFitCandidate, objective string) float64 {
	switch strings.ToLower(strings.TrimSpace(objective)) {
	case "reliability":
		return candidate.SuccessRate
	case "latency":
		if candidate.MedianDurationMS > 0 {
			return 1 / candidate.MedianDurationMS
		}
	case "throughput":
		if candidate.MedianGeneratedTPS > 0 {
			return candidate.MedianGeneratedTPS
		}
	}
	return candidate.Score
}

func makePipelinePathsRelative(pipeline *induction.Pipeline, template, output string) {
	if pipeline == nil {
		return
	}
	to, err := filepath.Abs(filepath.Dir(output))
	if err != nil {
		return
	}
	for i := range pipeline.Steps {
		for _, value := range []*string{&pipeline.Steps[i].Image, &pipeline.Steps[i].Document} {
			if *value == "" || induction.IsRemoteSource(*value) {
				continue
			}
			// LoadPipeline resolves relative attachments against the template
			// directory but may retain that directory as a relative prefix. Treat
			// the loaded path as relative to the current working directory once;
			// joining the template directory again would duplicate it.
			absolute, err := filepath.Abs(*value)
			if err != nil {
				continue
			}
			relative, err := filepath.Rel(to, absolute)
			if err == nil {
				*value = relative
			}
		}
	}
}

func printPipelineResolveReport(out interface{ Write([]byte) (int, error) }, report *pipelineResolveReport) error {
	for _, step := range report.Steps {
		if _, err := fmt.Fprintf(out, "%s: %s", step.Step, step.Status); err != nil {
			return err
		}
		if step.ResolvedModel != "" {
			if _, err := fmt.Fprintf(out, " -> %s", step.ResolvedModel); err != nil {
				return err
			}
		}
		if _, err := fmt.Fprintf(out, " (%s)\n", step.Reason); err != nil {
			return err
		}
	}
	if report.DryRun {
		_, err := fmt.Fprintln(out, "Dry run: no pipeline written.")
		return err
	}
	_, err := fmt.Fprintln(out, "Resolution complete.")
	return err
}
