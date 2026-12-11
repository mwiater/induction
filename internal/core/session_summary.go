package induction

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// SessionSummaryOptions selects the persisted inference-data directories to scan.
type SessionSummaryOptions struct {
	SessionsDirectory  string
	BatchesDirectory   string
	ArtifactsDirectory string
	ModelCatalogPath   string
}

// SessionSummary is a deterministic inventory and operational summary of persisted inference data.
type SessionSummary struct {
	GeneratedAt            time.Time                    `json:"generated_at"`
	Sessions               SessionSummarySessions       `json:"sessions"`
	Batches                SessionSummaryBatches        `json:"batches"`
	Artifacts              SessionSummaryArtifacts      `json:"artifacts"`
	Pipelines              []SessionSummaryPipeline     `json:"pipelines,omitempty"`
	Models                 []SessionSummaryModel        `json:"models,omitempty"`
	TopModels              []SessionSummaryModel        `json:"top_models,omitempty"`
	CatalogModels          []SessionSummaryCatalogModel `json:"catalog_models,omitempty"`
	UnderrepresentedModels []SessionSummaryCatalogModel `json:"underrepresented_models,omitempty"`
	Failures               []SessionSummaryFailure      `json:"failures,omitempty"`
	Reconciliation         SessionSummaryReconciliation `json:"reconciliation"`
	Issues                 []string                     `json:"issues,omitempty"`
}

type SessionSummarySessions struct {
	Files            int            `json:"files"`
	Loaded           int            `json:"loaded"`
	Invalid          int            `json:"invalid"`
	Errors           int            `json:"errors"`
	Snapshots        int            `json:"snapshots"`
	Messages         int            `json:"messages"`
	Bytes            int64          `json:"bytes"`
	FinalOutputBytes int64          `json:"final_output_bytes"`
	InputTypes       map[string]int `json:"input_types"`
	Types            map[string]int `json:"types"`
}

type SessionSummaryBatches struct {
	Files        int            `json:"files"`
	Loaded       int            `json:"loaded"`
	Invalid      int            `json:"invalid"`
	Items        int            `json:"items"`
	Completed    int            `json:"completed"`
	Failed       int            `json:"failed"`
	InvalidItems int            `json:"invalid_items"`
	Bytes        int64          `json:"bytes"`
	ByStatus     map[string]int `json:"by_status"`
	ByPipeline   map[string]int `json:"by_pipeline"`
}

type SessionSummaryArtifacts struct {
	Runs   int            `json:"runs"`
	Files  int            `json:"files"`
	Bytes  int64          `json:"bytes"`
	ByName map[string]int `json:"by_name"`
}

type SessionSummaryPipeline struct {
	Name        string    `json:"name"`
	Model       string    `json:"model"`
	Count       int       `json:"count"`
	Errors      int       `json:"errors"`
	Snapshots   int       `json:"snapshots"`
	LastUpdated time.Time `json:"last_updated,omitempty"`
}

type SessionSummaryModel struct {
	Name          string `json:"name"`
	Sessions      int    `json:"sessions"`
	PipelineSteps int    `json:"pipeline_steps"`
	Uses          int    `json:"uses"`
	Errors        int    `json:"errors"`
}

type SessionSummaryCatalogModel struct {
	Name          string `json:"name"`
	Sessions      int    `json:"sessions"`
	PipelineSteps int    `json:"pipeline_steps"`
	Uses          int    `json:"uses"`
}

type SessionSummaryFailure struct {
	Class string `json:"class"`
	Count int    `json:"count"`
}

type SessionSummaryReconciliation struct {
	ArtifactRunsWithoutSessions int `json:"artifact_runs_without_sessions"`
	SessionsWithoutArtifactRuns int `json:"sessions_without_artifact_runs"`
}

// BuildSessionSummary scans sessions, batches, and pipeline artifacts without contacting an inference server.
func BuildSessionSummary(options SessionSummaryOptions) (*SessionSummary, error) {
	if options.SessionsDirectory == "" {
		options.SessionsDirectory = ".sessions"
	}
	if options.BatchesDirectory == "" {
		options.BatchesDirectory = ".batches"
	}
	if options.ArtifactsDirectory == "" {
		options.ArtifactsDirectory = ".pipeline-artifacts"
	}
	if options.ModelCatalogPath == "" {
		options.ModelCatalogPath = "data/.local/v1_models.json"
	}

	result := &SessionSummary{GeneratedAt: time.Now().UTC(), Sessions: SessionSummarySessions{InputTypes: map[string]int{}, Types: map[string]int{}}, Batches: SessionSummaryBatches{ByStatus: map[string]int{}, ByPipeline: map[string]int{}}, Artifacts: SessionSummaryArtifacts{ByName: map[string]int{}}}
	sessionIDs := map[string]bool{}
	if err := scanSummarySessions(options.SessionsDirectory, result, sessionIDs); err != nil {
		return nil, err
	}
	if err := scanSummaryBatches(options.BatchesDirectory, result); err != nil {
		return nil, err
	}
	if err := scanSummaryModelCatalog(options.ModelCatalogPath, result); err != nil {
		return nil, err
	}
	artifactIDs, err := scanSummaryArtifacts(options.ArtifactsDirectory, result)
	if err != nil {
		return nil, err
	}
	for id := range artifactIDs {
		if !sessionIDs[id] {
			result.Reconciliation.ArtifactRunsWithoutSessions++
		}
	}
	for id := range sessionIDs {
		if !artifactIDs[id] {
			result.Reconciliation.SessionsWithoutArtifactRuns++
		}
	}
	sort.Slice(result.Pipelines, func(i, j int) bool {
		if result.Pipelines[i].Count != result.Pipelines[j].Count {
			return result.Pipelines[i].Count > result.Pipelines[j].Count
		}
		return result.Pipelines[i].Name < result.Pipelines[j].Name
	})
	sort.Slice(result.Models, func(i, j int) bool {
		if result.Models[i].Uses != result.Models[j].Uses {
			return result.Models[i].Uses > result.Models[j].Uses
		}
		return result.Models[i].Name < result.Models[j].Name
	})
	result.TopModels = append([]SessionSummaryModel(nil), result.Models...)
	if len(result.TopModels) > 10 {
		result.TopModels = result.TopModels[:10]
	}
	sort.Slice(result.Failures, func(i, j int) bool {
		if result.Failures[i].Count != result.Failures[j].Count {
			return result.Failures[i].Count > result.Failures[j].Count
		}
		return result.Failures[i].Class < result.Failures[j].Class
	})
	return result, nil
}

func scanSummarySessions(directory string, result *SessionSummary, ids map[string]bool) error {
	entries, err := os.ReadDir(directory)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("summarize sessions: list %q: %w", directory, err)
	}
	pipelines, models, failures := map[string]*SessionSummaryPipeline{}, map[string]*SessionSummaryModel{}, map[string]*SessionSummaryFailure{}
	for _, entry := range entries {
		if entry.IsDir() || strings.ToLower(filepath.Ext(entry.Name())) != ".json" {
			continue
		}
		result.Sessions.Files++
		path := filepath.Join(directory, entry.Name())
		info, statErr := entry.Info()
		if statErr == nil {
			result.Sessions.Bytes += info.Size()
		}
		data, readErr := os.ReadFile(path)
		if readErr != nil {
			result.Sessions.Invalid++
			result.Issues = append(result.Issues, path+": "+readErr.Error())
			continue
		}
		var session ChatSession
		if err := json.Unmarshal(data, &session); err != nil {
			result.Sessions.Invalid++
			result.Issues = append(result.Issues, path+": "+err.Error())
			continue
		}
		result.Sessions.Loaded++
		ids[session.ID] = true
		result.Sessions.Types[session.Type]++
		result.Sessions.Snapshots += len(session.Snapshots)
		result.Sessions.Messages += len(session.Messages)
		result.Sessions.FinalOutputBytes += int64(len(session.FinalOutput))
		for _, snapshot := range session.Snapshots {
			if snapshot == nil {
				continue
			}
			if snapshot.InputType != "" {
				result.Sessions.InputTypes[snapshot.InputType]++
			}
			if snapshot.ModelID != "" {
				model := models[snapshot.ModelID]
				if model == nil {
					model = &SessionSummaryModel{Name: snapshot.ModelID}
					models[snapshot.ModelID] = model
				}
				model.PipelineSteps++
				model.Uses++
			}
		}
		if strings.TrimSpace(session.Error) != "" {
			result.Sessions.Errors++
			class := summaryFailureClass(session.Error)
			if failures[class] == nil {
				failures[class] = &SessionSummaryFailure{Class: class}
			}
			failures[class].Count++
		}
		name := session.Title
		if strings.TrimSpace(name) == "" {
			name = session.Type
		}
		if name == "" {
			name = "unknown"
		}
		p := pipelines[name]
		if p == nil {
			p = &SessionSummaryPipeline{Name: name}
			pipelines[name] = p
		}
		p.Count++
		p.Snapshots += len(session.Snapshots)
		if session.UpdatedAt.After(p.LastUpdated) {
			p.LastUpdated = session.UpdatedAt
		}
		if strings.TrimSpace(session.Error) != "" {
			p.Errors++
		}
		model := session.Model
		if model == "" {
			for i := len(session.Snapshots) - 1; i >= 0; i-- {
				if session.Snapshots[i] != nil && session.Snapshots[i].ModelID != "" {
					model = session.Snapshots[i].ModelID
					break
				}
			}
		}
		if model == "" {
			model = "unknown"
		}
		if p.Model != "" && p.Model != model && p.Model != "multiple" {
			p.Model = "multiple"
		} else if p.Model == "" {
			p.Model = model
		}
		m := models[model]
		if m == nil {
			m = &SessionSummaryModel{Name: model}
			models[model] = m
		}
		m.Sessions++
		m.Uses++
		if strings.TrimSpace(session.Error) != "" {
			m.Errors++
		}
	}
	for _, v := range pipelines {
		result.Pipelines = append(result.Pipelines, *v)
	}
	for _, v := range models {
		result.Models = append(result.Models, *v)
	}
	for _, v := range failures {
		result.Failures = append(result.Failures, *v)
	}
	return nil
}

func scanSummaryModelCatalog(path string, result *SessionSummary) error {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("summarize models: read %q: %w", path, err)
	}
	var envelope struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		result.Issues = append(result.Issues, path+": "+err.Error())
		return nil
	}
	used := make(map[string]SessionSummaryModel, len(result.Models))
	for _, model := range result.Models {
		used[model.Name] = model
	}
	for _, entry := range envelope.Data {
		if strings.TrimSpace(entry.ID) == "" {
			continue
		}
		model := used[entry.ID]
		result.CatalogModels = append(result.CatalogModels, SessionSummaryCatalogModel{Name: entry.ID, Sessions: model.Sessions, PipelineSteps: model.PipelineSteps, Uses: model.Uses})
	}
	sort.Slice(result.CatalogModels, func(i, j int) bool {
		if result.CatalogModels[i].Uses != result.CatalogModels[j].Uses {
			return result.CatalogModels[i].Uses < result.CatalogModels[j].Uses
		}
		return result.CatalogModels[i].Name < result.CatalogModels[j].Name
	})
	for _, model := range result.CatalogModels {
		if model.Uses == 0 || len(result.UnderrepresentedModels) < 10 {
			result.UnderrepresentedModels = append(result.UnderrepresentedModels, model)
		}
	}
	return nil
}

func scanSummaryBatches(directory string, result *SessionSummary) error {
	entries, err := os.ReadDir(directory)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("summarize batches: list %q: %w", directory, err)
	}
	for _, entry := range entries {
		if entry.IsDir() || strings.ToLower(filepath.Ext(entry.Name())) != ".json" {
			continue
		}
		result.Batches.Files++
		path := filepath.Join(directory, entry.Name())
		if info, e := entry.Info(); e == nil {
			result.Batches.Bytes += info.Size()
		}
		data, e := os.ReadFile(path)
		if e != nil {
			result.Batches.Invalid++
			continue
		}
		var batch Batch
		if e = json.Unmarshal(data, &batch); e != nil {
			result.Batches.Invalid++
			continue
		}
		result.Batches.Loaded++
		result.Batches.ByStatus[string(batch.Status)]++
		result.Batches.ByPipeline[batch.Pipeline]++
		for _, item := range batch.Items {
			result.Batches.Items++
			switch item.Status {
			case BatchItemCompleted:
				result.Batches.Completed++
			case BatchItemFailed:
				result.Batches.Failed++
			case BatchItemInvalid:
				result.Batches.InvalidItems++
			}
		}
	}
	return nil
}

func scanSummaryArtifacts(directory string, result *SessionSummary) (map[string]bool, error) {
	ids := map[string]bool{}
	entries, err := os.ReadDir(directory)
	if os.IsNotExist(err) {
		return ids, nil
	}
	if err != nil {
		return nil, fmt.Errorf("summarize artifacts: list %q: %w", directory, err)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		ids[entry.Name()] = true
		result.Artifacts.Runs++
		err := filepath.WalkDir(filepath.Join(directory, entry.Name()), func(path string, d os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() {
				return nil
			}
			result.Artifacts.Files++
			if info, e := d.Info(); e == nil {
				result.Artifacts.Bytes += info.Size()
			}
			name := d.Name()
			result.Artifacts.ByName[name]++
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("summarize artifacts: walk %q: %w", entry.Name(), err)
		}
	}
	return ids, nil
}

func summaryFailureClass(message string) string {
	lower := strings.ToLower(message)
	switch {
	case strings.Contains(lower, "context size") || strings.Contains(lower, "context_length"):
		return "context_limit"
	case strings.Contains(lower, "timed out") || strings.Contains(lower, "deadline exceeded") || strings.Contains(lower, "timeout"):
		return "timeout"
	case strings.Contains(lower, "failed to load") || strings.Contains(lower, "model limit"):
		return "model_runtime"
	case strings.Contains(lower, "invalid json") || strings.Contains(lower, "invalid json object") || strings.Contains(lower, "did not produce a decision"):
		return "invalid_output"
	case strings.Contains(lower, "tool-call limit") || strings.Contains(lower, "tool call"):
		return "tool_limit"
	case strings.Contains(lower, "canceled") || strings.Contains(lower, "cancelled"):
		return "cancelled"
	default:
		return "other"
	}
}
