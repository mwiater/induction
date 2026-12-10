package induction

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// ModelFitOptions controls historical model-fit generation.
type ModelFitOptions struct {
	SessionsDirectory string
	OutputPath        string
	// Objective controls candidate ranking: balanced, reliability, latency, or throughput.
	Objective string
	// MinObservations is the minimum evidence required for a candidate to be recommended.
	MinObservations int
	Progress        func(ModelFitProgress)
}

// ModelFitProgress describes one observable phase of model-fit generation.
type ModelFitProgress struct {
	Phase   string
	Current int
	Total   int
	Message string
}

// ModelFit is the persisted, historical source of truth used by model fitting.
type ModelFit struct {
	SchemaVersion int                `json:"schema_version"`
	GeneratedAt   time.Time          `json:"generated_at"`
	Source        ModelFitSource     `json:"source"`
	Shapes        []ModelFitShape    `json:"shapes"`
	Statistics    ModelFitStatistics `json:"statistics"`
}

type ModelFitSource struct {
	SessionsDirectory string `json:"sessions_directory"`
	FilesScanned      int    `json:"files_scanned"`
	FilesLoaded       int    `json:"files_loaded"`
	FilesInvalid      int    `json:"files_invalid"`
}

type ModelFitStatistics struct {
	SnapshotsScanned    int `json:"snapshots_scanned"`
	SuccessfulSnapshots int `json:"successful_snapshots"`
	FailedSnapshots     int `json:"failed_snapshots"`
}

// ModelFitShape is a normalized pipeline-step signature and its ranked models.
type ModelFitShape struct {
	ShapeKey         string              `json:"shape_key"`
	InputType        string              `json:"input_type"`
	OutputType       string              `json:"output_type"`
	TaskMode         string              `json:"task_mode"`
	ToolMode         string              `json:"tool_mode"`
	ToolAvailability string              `json:"tool_availability"`
	AttachmentCount  int                 `json:"attachment_count"`
	PromptSize       string              `json:"prompt_size"`
	FirstObservedAt  *time.Time          `json:"first_observed_at,omitempty"`
	LastObservedAt   *time.Time          `json:"last_observed_at,omitempty"`
	Models           []ModelFitCandidate `json:"models"`
}

type ModelFitCandidate struct {
	Model              string     `json:"model"`
	SuccessfulRuns     int        `json:"successful_runs"`
	FailedRuns         int        `json:"failed_runs"`
	SuccessRate        float64    `json:"success_rate"`
	MedianGeneratedTPS float64    `json:"median_generated_tps,omitempty"`
	MedianDurationMS   float64    `json:"median_duration_ms,omitempty"`
	MedianPromptBytes  int        `json:"median_prompt_bytes,omitempty"`
	MedianPromptTPS    float64    `json:"median_prompt_tps,omitempty"`
	MedianTTFTMS       float64    `json:"median_ttft_ms,omitempty"`
	P90DurationMS      float64    `json:"p90_duration_ms,omitempty"`
	ValidJSONRuns      int        `json:"valid_json_runs,omitempty"`
	InvalidJSONRuns    int        `json:"invalid_json_runs,omitempty"`
	FormatSuccessRate  float64    `json:"format_success_rate,omitempty"`
	Score              float64    `json:"score,omitempty"`
	MetricCoverage     float64    `json:"metric_coverage"`
	Recommended        bool       `json:"recommended"`
	FirstObservedAt    *time.Time `json:"first_observed_at,omitempty"`
	LastObservedAt     *time.Time `json:"last_observed_at,omitempty"`
	Confidence         string     `json:"confidence"`
}

type modelFitAccumulator struct {
	Model           string
	Good            int
	Bad             int
	Times           []float64
	TPS             []float64
	PromptTPS       []float64
	TTFT            []float64
	Bytes           []int
	ValidJSON       int
	InvalidJSON     int
	FirstObservedAt *time.Time
	LastObservedAt  *time.Time
}

// BuildModelFit scans persisted sessions and produces a deterministic model-fit index.
func BuildModelFit(options ModelFitOptions) (*ModelFit, error) {
	if options.SessionsDirectory == "" {
		options.SessionsDirectory = ".sessions"
	}
	if options.OutputPath == "" {
		options.OutputPath = filepath.Join("data", ".local", "models", "modelsFit.json")
	}
	options.Objective = normalizeModelFitObjective(options.Objective)
	if options.MinObservations < 0 {
		options.MinObservations = 0
	}
	entries, err := os.ReadDir(options.SessionsDirectory)
	if err != nil {
		return nil, fmt.Errorf("model fit: read sessions directory: %w", err)
	}
	jsonFiles := 0
	for _, entry := range entries {
		if !entry.IsDir() && filepath.Ext(entry.Name()) == ".json" {
			jsonFiles++
		}
	}
	modelFitProgress(options, "scan", 0, jsonFiles, fmt.Sprintf("scanning %s", options.SessionsDirectory))
	groups := map[string]map[string]*modelFitAccumulator{}
	result := &ModelFit{SchemaVersion: 2, GeneratedAt: time.Now().UTC(), Source: ModelFitSource{SessionsDirectory: options.SessionsDirectory}}
	processed := 0
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		result.Source.FilesScanned++
		processed++
		modelFitProgress(options, "scan", processed, jsonFiles, fmt.Sprintf("reading %s", entry.Name()))
		path := filepath.Join(options.SessionsDirectory, entry.Name())
		session, loadErr := LoadChatSession(path)
		if loadErr != nil {
			result.Source.FilesInvalid++
			modelFitProgress(options, "scan", processed, jsonFiles, fmt.Sprintf("skipped invalid session %s", entry.Name()))
			continue
		}
		result.Source.FilesLoaded++
		for _, snapshot := range session.Snapshots {
			if snapshot == nil {
				continue
			}
			result.Statistics.SnapshotsScanned++
			model := strings.TrimSpace(snapshot.ModelID)
			if model == "" && snapshot.Request != nil {
				if value, ok := snapshot.Request["model"].(string); ok {
					model = strings.TrimSpace(value)
				}
			}
			if model == "" {
				continue
			}
			shape := modelFitShapeFor(snapshot)
			key := modelFitShapeKey(shape)
			if groups[key] == nil {
				groups[key] = map[string]*modelFitAccumulator{}
			}
			acc := groups[key][model]
			if acc == nil {
				acc = &modelFitAccumulator{Model: model}
				groups[key][model] = acc
			}
			observeModelFitTime(acc, snapshot.CollectedAt)
			if snapshot.Outcome != nil && strings.EqualFold(snapshot.Outcome.Status, "completed") {
				acc.Good++
				result.Statistics.SuccessfulSnapshots++
				if snapshot.Timing != nil {
					acc.Times = append(acc.Times, snapshot.Timing.DurationMS)
				}
				if tps, ok := snapshotGeneratedTPS(snapshot); ok {
					acc.TPS = append(acc.TPS, tps)
				}
				if promptTPS, ok := snapshotMetric(snapshot, "llamacpp:prompt_tokens_seconds", "prompt_tokens_seconds"); ok {
					acc.PromptTPS = append(acc.PromptTPS, promptTPS)
				}
				if snapshot.Timing != nil && snapshot.Timing.TimeToFirstTokenMS != nil {
					acc.TTFT = append(acc.TTFT, *snapshot.Timing.TimeToFirstTokenMS)
				}
				if snapshot.Workload != nil {
					acc.Bytes = append(acc.Bytes, snapshot.Workload.PromptBytes)
				}
				if jsonValidity(snapshot) == 1 {
					acc.ValidJSON++
				}
				if jsonValidity(snapshot) == -1 {
					acc.InvalidJSON++
				}
			} else {
				acc.Bad++
				result.Statistics.FailedSnapshots++
			}
		}
	}
	modelFitProgress(options, "analyze", result.Statistics.SnapshotsScanned, result.Statistics.SnapshotsScanned, fmt.Sprintf("derived %d historical snapshot observations", result.Statistics.SnapshotsScanned))
	for key, models := range groups {
		shape := parseModelFitShapeKey(key)
		for _, acc := range models {
			total := acc.Good + acc.Bad
			candidate := ModelFitCandidate{Model: acc.Model, SuccessfulRuns: acc.Good, FailedRuns: acc.Bad, SuccessRate: float64(acc.Good) / float64(total), Confidence: modelFitConfidence(total)}
			candidate.MedianGeneratedTPS = medianFloat(acc.TPS)
			candidate.MedianDurationMS = medianFloat(acc.Times)
			candidate.MedianPromptBytes = medianInt(acc.Bytes)
			candidate.MedianPromptTPS = medianFloat(acc.PromptTPS)
			candidate.MedianTTFTMS = medianFloat(acc.TTFT)
			candidate.P90DurationMS = percentileFloat(acc.Times, .90)
			candidate.FirstObservedAt = acc.FirstObservedAt
			candidate.LastObservedAt = acc.LastObservedAt
			formatRuns := acc.ValidJSON + acc.InvalidJSON
			if formatRuns > 0 {
				candidate.FormatSuccessRate = float64(acc.ValidJSON) / float64(formatRuns)
			}
			shape.Models = append(shape.Models, candidate)
		}
		shape.ShapeKey = modelFitShapeKey(shape)
		for _, candidate := range shape.Models {
			if candidate.FirstObservedAt != nil && (shape.FirstObservedAt == nil || candidate.FirstObservedAt.Before(*shape.FirstObservedAt)) {
				value := *candidate.FirstObservedAt
				shape.FirstObservedAt = &value
			}
			if candidate.LastObservedAt != nil && (shape.LastObservedAt == nil || candidate.LastObservedAt.After(*shape.LastObservedAt)) {
				value := *candidate.LastObservedAt
				shape.LastObservedAt = &value
			}
		}
		modelFitScoreShape(&shape, options.Objective, options.MinObservations)
		sort.Slice(shape.Models, func(i, j int) bool {
			if shape.Models[i].Score != shape.Models[j].Score {
				return shape.Models[i].Score > shape.Models[j].Score
			}
			if shape.Models[i].SuccessRate != shape.Models[j].SuccessRate {
				return shape.Models[i].SuccessRate > shape.Models[j].SuccessRate
			}
			if shape.Models[i].MedianGeneratedTPS != shape.Models[j].MedianGeneratedTPS {
				return shape.Models[i].MedianGeneratedTPS > shape.Models[j].MedianGeneratedTPS
			}
			if shape.Models[i].SuccessfulRuns != shape.Models[j].SuccessfulRuns {
				return shape.Models[i].SuccessfulRuns > shape.Models[j].SuccessfulRuns
			}
			return shape.Models[i].Model < shape.Models[j].Model
		})
		result.Shapes = append(result.Shapes, shape)
	}
	modelFitProgress(options, "rank", len(result.Shapes), len(result.Shapes), fmt.Sprintf("ranked models for %d step shapes", len(result.Shapes)))
	sort.Slice(result.Shapes, func(i, j int) bool { return modelFitShapeKey(result.Shapes[i]) < modelFitShapeKey(result.Shapes[j]) })
	if err := os.MkdirAll(filepath.Dir(options.OutputPath), 0o755); err != nil {
		return nil, fmt.Errorf("model fit: create output directory: %w", err)
	}
	modelFitProgress(options, "write", 0, 1, fmt.Sprintf("writing %s", options.OutputPath))
	data, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("model fit: encode output: %w", err)
	}
	data = append(data, '\n')
	if err := os.WriteFile(options.OutputPath, data, 0o644); err != nil {
		return nil, fmt.Errorf("model fit: write output: %w", err)
	}
	return result, nil
}

func normalizeModelFitObjective(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "reliability", "latency", "throughput":
		return strings.ToLower(strings.TrimSpace(value))
	default:
		return "balanced"
	}
}

func modelFitScoreShape(shape *ModelFitShape, objective string, minObservations int) {
	if shape == nil || len(shape.Models) == 0 {
		return
	}
	maxTPS, maxPromptTPS, minDuration, minTTFT := 0.0, 0.0, math.Inf(1), math.Inf(1)
	for _, c := range shape.Models {
		maxTPS = math.Max(maxTPS, c.MedianGeneratedTPS)
		maxPromptTPS = math.Max(maxPromptTPS, c.MedianPromptTPS)
		if c.MedianDurationMS > 0 {
			minDuration = math.Min(minDuration, c.MedianDurationMS)
		}
		if c.MedianTTFTMS > 0 {
			minTTFT = math.Min(minTTFT, c.MedianTTFTMS)
		}
	}
	for i := range shape.Models {
		c := &shape.Models[i]
		tps := safeRatio(c.MedianGeneratedTPS, maxTPS)
		promptTPS := safeRatio(c.MedianPromptTPS, maxPromptTPS)
		latency := inverseRatio(c.MedianDurationMS, minDuration)
		ttft := inverseRatio(c.MedianTTFTMS, minTTFT)
		format := c.FormatSuccessRate
		if c.ValidJSONRuns+c.InvalidJSONRuns == 0 {
			format = c.SuccessRate
		}
		availableMetrics := 0
		if c.MedianGeneratedTPS > 0 {
			availableMetrics++
		}
		if c.MedianPromptTPS > 0 {
			availableMetrics++
		}
		if c.MedianDurationMS > 0 {
			availableMetrics++
		}
		if c.MedianTTFTMS > 0 {
			availableMetrics++
		}
		c.MetricCoverage = float64(availableMetrics) / 4
		weights := [5]float64{.30, .20, .20, .15, .15} // reliability, speed, latency, TTFT, format
		switch objective {
		case "reliability":
			weights = [5]float64{.60, .05, .05, .05, .25}
		case "latency":
			weights = [5]float64{.20, .10, .40, .25, .05}
		case "throughput":
			weights = [5]float64{.20, .45, .15, .05, .15}
		}
		raw := c.SuccessRate*weights[0] + math.Max(tps, promptTPS)*weights[1] + latency*weights[2] + ttft*weights[3] + format*weights[4]
		evidence := 0.75 + 0.25*float64(c.SuccessfulRuns)/float64(c.SuccessfulRuns+5)
		// Missing telemetry is uncertainty, not zero performance. Keep partial
		// scores usable while preventing sparse telemetry from winning over a
		// fully observed candidate.
		coveragePenalty := 0.75 + 0.25*c.MetricCoverage
		c.Score = raw * evidence * coveragePenalty
		threshold := minObservations
		if threshold == 0 {
			threshold = 5
		}
		c.Recommended = c.SuccessfulRuns >= threshold
	}
}

func safeRatio(value, max float64) float64 {
	if value <= 0 || max <= 0 {
		return 0
	}
	return value / max
}
func inverseRatio(value, best float64) float64 {
	if value <= 0 || math.IsInf(best, 1) || best <= 0 {
		return 0
	}
	return best / value
}

func snapshotMetric(snapshot *ModelSnapshot, keys ...string) (float64, bool) {
	if snapshot == nil || snapshot.Metrics == nil {
		return 0, false
	}
	for _, key := range keys {
		if value, ok := snapshot.Metrics.Entries[key]; ok {
			switch v := value.(type) {
			case float64:
				return v, v > 0
			case float32:
				return float64(v), v > 0
			case int:
				return float64(v), v > 0
			}
		}
	}
	return 0, false
}

// jsonValidity returns 1 for valid JSON, -1 for invalid JSON, and 0 when the
// snapshot is not a JSON-output observation.
func jsonValidity(snapshot *ModelSnapshot) int {
	if snapshot == nil || (snapshot.OutputType != "json" && snapshot.OutputType != "json_schema") {
		return 0
	}
	for i := len(snapshot.Interaction) - 1; i >= 0; i-- {
		content := strings.TrimSpace(snapshot.Interaction[i].Content)
		if content != "" {
			var value any
			if json.Unmarshal([]byte(content), &value) == nil {
				return 1
			}
			return -1
		}
	}
	return -1
}

func snapshotGeneratedTPS(snapshot *ModelSnapshot) (float64, bool) {
	if snapshot == nil || snapshot.Metrics == nil {
		return 0, false
	}
	for _, key := range []string{"llamacpp:predicted_tokens_seconds", "predicted_tokens_seconds", "generation_tokens_per_second"} {
		if value, ok := snapshot.Metrics.Entries[key]; ok {
			switch number := value.(type) {
			case float64:
				if number > 0 {
					return number, true
				}
			case float32:
				if number > 0 {
					return float64(number), true
				}
			case int:
				if number > 0 {
					return float64(number), true
				}
			}
		}
	}
	return 0, false
}

func modelFitProgress(options ModelFitOptions, phase string, current, total int, message string) {
	if options.Progress != nil {
		options.Progress(ModelFitProgress{Phase: phase, Current: current, Total: total, Message: message})
	}
}

func modelFitShapeFor(snapshot *ModelSnapshot) ModelFitShape {
	shape := ModelFitShape{InputType: snapshot.InputType, OutputType: snapshot.OutputType, TaskMode: "generation", ToolMode: modelFitToolMode(snapshot), ToolAvailability: modelFitToolAvailability(snapshot)}
	if snapshot.OutputType == "classification" {
		shape.TaskMode = "classification"
	}
	if snapshot.Workload != nil {
		shape.AttachmentCount = snapshot.Workload.AttachmentCount
		shape.PromptSize = promptSizeBucket(snapshot.Workload.PromptBytes)
	}
	return shape
}

func promptSizeBucket(value int) string {
	switch {
	case value <= 1000:
		return "small"
	case value <= 10000:
		return "medium"
	default:
		return "large"
	}
}

func modelFitShapeKey(shape ModelFitShape) string {
	return fmt.Sprintf("%s|%s|%s|%s|%s|%d|%s", shape.InputType, shape.OutputType, shape.TaskMode, shape.ToolMode, shape.ToolAvailability, shape.AttachmentCount, shape.PromptSize)
}

func parseModelFitShapeKey(key string) ModelFitShape {
	var shape ModelFitShape
	fmt.Sscanf(key, "%s|%s|%s|%s|%d|%s", &shape.InputType, &shape.OutputType, &shape.TaskMode, &shape.ToolMode, &shape.AttachmentCount, &shape.PromptSize)
	parts := strings.Split(key, "|")
	if len(parts) == 7 {
		shape.InputType, shape.OutputType, shape.TaskMode, shape.ToolMode, shape.ToolAvailability, shape.PromptSize = parts[0], parts[1], parts[2], parts[3], parts[4], parts[6]
		fmt.Sscanf(parts[5], "%d", &shape.AttachmentCount)
	}
	shape.ShapeKey = key
	return shape
}

func modelFitToolMode(snapshot *ModelSnapshot) string {
	if snapshot == nil {
		return "none"
	}
	// Use the explicit booleans. Outcome strings are populated with values such
	// as "not_available" and "model_did_not_request", so their presence does
	// not mean the step actually used a tool.
	application := snapshot.ApplicationToolsUsed
	mcp := snapshot.MCPToolsUsed
	switch {
	case application && mcp:
		return "mixed"
	case application:
		return "application"
	case mcp:
		return "mcp"
	default:
		return "none"
	}
}

func modelFitToolAvailability(snapshot *ModelSnapshot) string {
	if snapshot == nil {
		return "none"
	}
	application := snapshot.ApplicationToolsAvailable
	mcp := snapshot.MCPToolsAvailable
	switch {
	case application && mcp:
		return "mixed"
	case application:
		return "application"
	case mcp:
		return "mcp"
	default:
		return "none"
	}
}

func observeModelFitTime(acc *modelFitAccumulator, value time.Time) {
	if acc == nil || value.IsZero() {
		return
	}
	if acc.FirstObservedAt == nil || value.Before(*acc.FirstObservedAt) {
		observed := value
		acc.FirstObservedAt = &observed
	}
	if acc.LastObservedAt == nil || value.After(*acc.LastObservedAt) {
		observed := value
		acc.LastObservedAt = &observed
	}
}

func observeShapeTime(shape *ModelFitShape, value time.Time) {
	if shape == nil || value.IsZero() {
		return
	}
	if shape.FirstObservedAt == nil || value.Before(*shape.FirstObservedAt) {
		observed := value
		shape.FirstObservedAt = &observed
	}
	if shape.LastObservedAt == nil || value.After(*shape.LastObservedAt) {
		observed := value
		shape.LastObservedAt = &observed
	}
}

func modelFitConfidence(total int) string {
	if total >= 20 {
		return "high"
	}
	if total >= 5 {
		return "medium"
	}
	return "low"
}
func medianFloat(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sort.Float64s(values)
	middle := (len(values) - 1) / 2
	if len(values)%2 == 1 {
		return values[middle]
	}
	return (values[middle] + values[middle+1]) / 2
}

func percentileFloat(values []float64, percentile float64) float64 {
	if len(values) == 0 {
		return 0
	}
	copyValues := append([]float64(nil), values...)
	sort.Float64s(copyValues)
	index := int(math.Ceil(percentile*float64(len(copyValues)))) - 1
	if index < 0 {
		index = 0
	}
	if index >= len(copyValues) {
		index = len(copyValues) - 1
	}
	return copyValues[index]
}
func medianInt(values []int) int {
	if len(values) == 0 {
		return 0
	}
	sort.Ints(values)
	return values[len(values)/2]
}
