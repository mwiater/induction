// Package evals discovers and stores structured Hugging Face model evaluations.
package evals

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/mwiater/induction/internal/modelmanager"
)

const SchemaVersion = 2

// ModelInfoClient retrieves selected Hub model metadata using the hf CLI.
type ModelInfoClient interface {
	ModelInfo(context.Context, string, []string) (map[string]any, error)
}

// StructuredEvaluationClient retrieves repository .eval_results files when
// the model-info expansion does not contain a usable evaluation list.
type StructuredEvaluationClient interface {
	EvaluationMetadata(context.Context, string, ...string) (map[string]any, error)
}

// Registry is the durable model-evaluation snapshot.
type Registry struct {
	SchemaVersion  int                   `json:"schema_version"`
	Metadata       Metadata              `json:"metadata"`
	Models         map[string]Model      `json:"models"`
	Repositories   map[string]Repository `json:"repositories"`
	Evaluations    map[string]Evaluation `json:"evaluations"`
	MigratedFromV1 bool                  `json:"-"`
	CatalogChanged bool                  `json:"-"`
}

// Metadata contains semantic registry timestamps.
type Metadata struct {
	CreatedAt      time.Time `json:"created_at"`
	LastUpdated    time.Time `json:"last_updated"`
	CatalogVersion string    `json:"catalog_version,omitempty"`
}

// Model is one inventory identity and its current and historical evidence.
type Model struct {
	ModelID          string          `json:"model_id"`
	ServerID         *string         `json:"server_id"`
	ModelPath        *string         `json:"model_path"`
	ArtifactPath     *string         `json:"artifact_path"`
	ArtifactRevision *string         `json:"artifact_revision"`
	ArtifactDigest   *string         `json:"artifact_digest"`
	Quantization     *string         `json:"quantization"`
	RepositoryID     *string         `json:"repository_id"`
	ModelCardURL     *string         `json:"model_card_url"`
	Active           bool            `json:"active"`
	BaseModels       []LineageEdge   `json:"base_models"`
	Lineage          []LineageEdge   `json:"lineage"`
	EvaluationRefs   []EvaluationRef `json:"evaluation_refs"`
	HistoricalRefs   []EvaluationRef `json:"historical_refs"`
	EvaluationStatus string          `json:"evaluation_status"`
	DiscoveryStatus  string          `json:"discovery_status"`
	DiagnosticCodes  []string        `json:"diagnostic_codes"`
	FirstDiscovered  time.Time       `json:"first_discovered"`
	LastUpdated      time.Time       `json:"last_updated"`
}

// LineageEdge records an explicit parent declaration.
type LineageEdge struct {
	Child        string `json:"child"`
	Parent       string `json:"parent"`
	Relationship string `json:"relationship"`
	Evidence     string `json:"evidence"`
}

// EvaluationRef attributes an evaluation to a local inventory model.
type EvaluationRef struct {
	EvaluationID        string         `json:"evaluation_id"`
	Attribution         string         `json:"attribution"`
	ExactModel          *bool          `json:"exact_model"`
	IsBaseModel         *bool          `json:"is_base_model"`
	EvaluatedRepository *string        `json:"evaluated_repository"`
	LineageDepth        *int           `json:"lineage_depth"`
	LineagePaths        [][]string     `json:"lineage_paths"`
	Evidence            map[string]any `json:"evidence"`
	Provisional         bool           `json:"provisional"`
}

// Repository stores lineage and source state for a Hub repository.
type Repository struct {
	RepositoryID    string            `json:"repository_id"`
	ModelCardURL    string            `json:"model_card_url"`
	Revision        *string           `json:"revision"`
	BaseModels      []LineageEdge     `json:"base_models"`
	SourceStates    map[string]string `json:"source_states"`
	EvaluationIDs   []string          `json:"evaluation_ids"`
	FirstDiscovered time.Time         `json:"first_discovered"`
	LastUpdated     time.Time         `json:"last_updated"`
}

// Evaluation is a normalized structured score.
type Evaluation struct {
	EvaluationID        string         `json:"evaluation_id"`
	SourceRepository    string         `json:"source_repository"`
	SourceType          string         `json:"source_type"`
	SourceLocator       string         `json:"source_locator"`
	SourceURL           string         `json:"source_url"`
	SubmissionURL       *string        `json:"submission_url,omitempty"`
	SourceRevision      *string        `json:"source_revision"`
	EvaluatedModel      *string        `json:"evaluated_model"`
	EvaluatedRepository *string        `json:"evaluated_repository"`
	DatasetID           string         `json:"dataset_id"`
	BenchmarkFamily     string         `json:"benchmark_family,omitempty"`
	DatasetName         *string        `json:"dataset_name"`
	DatasetRevision     *string        `json:"dataset_revision"`
	TaskID              *string        `json:"task_id"`
	DatasetConfig       *string        `json:"dataset_config"`
	DatasetSplit        *string        `json:"dataset_split"`
	MetricName          *string        `json:"metric_name"`
	MetricValue         any            `json:"metric_value"`
	MetricUnit          *string        `json:"metric_unit"`
	MetricDirection     *string        `json:"metric_direction"`
	MetricMin           *float64       `json:"metric_min"`
	MetricMax           *float64       `json:"metric_max"`
	EvaluationConfig    map[string]any `json:"evaluation_config"`
	Evaluator           *string        `json:"evaluator"`
	EvaluationDate      *string        `json:"evaluation_date"`
	Notes               *string        `json:"notes"`
	Verified            *bool          `json:"verified"`
	Community           *bool          `json:"community"`
	PullRequest         *string        `json:"pull_request"`
	RawData             map[string]any `json:"raw_data"`
	SourceExtra         map[string]any `json:"source_extra,omitempty"`
	Submitter           *string        `json:"submitter,omitempty"`
	MetricRuleID        *string        `json:"metric_rule_id,omitempty"`
	MetadataIssue       string         `json:"metadata_issue,omitempty"`
	ProtocolSignature   *string        `json:"protocol_signature,omitempty"`
	ContentHash         string         `json:"content_hash"`
	Status              string         `json:"status"`
	FirstDiscovered     time.Time      `json:"first_discovered"`
	LastUpdated         time.Time      `json:"last_updated"`
	WithdrawnAt         *time.Time     `json:"withdrawn_at"`
}

type discoveryResult struct {
	refs     []EvaluationRef
	evals    map[string]Evaluation
	edges    []LineageEdge
	state    string
	revision string
	err      error
}

// Progress reports a completed inventory model or a repository about to be
// queried. Counts are per inventory model; repository work can grow by lineage.
type Progress struct {
	Stage           string
	Processed       int
	Total           int
	ModelID         string
	RepositoryID    string
	Status          string
	DiscoveryStatus string
	EvaluationCount int
	LineageDepth    int
	DiagnosticCodes []string
	SourceState     string
	AcceptedMetrics int
	Error           string
}

// ProgressFunc receives immutable, synchronous discovery updates.
type ProgressFunc func(Progress)

// NewRegistry returns a valid empty v1 registry.
func NewRegistry(now time.Time) *Registry {
	now = now.UTC()
	return &Registry{SchemaVersion: SchemaVersion, Metadata: Metadata{CreatedAt: now, LastUpdated: now, CatalogVersion: MetricCatalogVersion}, Models: map[string]Model{}, Repositories: map[string]Repository{}, Evaluations: map[string]Evaluation{}}
}

// Validate checks schema version, required maps, enums, references and timestamps.
func (r *Registry) Validate() error {
	if r == nil || (r.SchemaVersion != 1 && r.SchemaVersion != SchemaVersion) {
		return fmt.Errorf("unsupported model evaluation schema version")
	}
	if r.Models == nil || r.Repositories == nil || r.Evaluations == nil {
		return errors.New("registry collections must be objects")
	}
	for key, m := range r.Models {
		if key != m.ModelID || m.EvaluationStatus == "" || m.DiscoveryStatus == "" || m.BaseModels == nil || m.Lineage == nil || m.EvaluationRefs == nil || m.HistoricalRefs == nil || m.DiagnosticCodes == nil {
			return fmt.Errorf("invalid model %q", key)
		}
		for _, ref := range m.EvaluationRefs {
			if _, ok := r.Evaluations[ref.EvaluationID]; !ok {
				return fmt.Errorf("model %q references missing evaluation %q", key, ref.EvaluationID)
			}
			if ref.Attribution != "exact_artifact" && ref.Attribution != "direct_repository" && ref.Attribution != "inherited_base" && ref.Attribution != "unknown" {
				return fmt.Errorf("invalid attribution %q", ref.Attribution)
			}
		}
	}
	for key, repository := range r.Repositories {
		if key != repository.RepositoryID || repository.BaseModels == nil || repository.SourceStates == nil || repository.EvaluationIDs == nil {
			return fmt.Errorf("invalid repository %q", key)
		}
		for _, id := range repository.EvaluationIDs {
			if _, ok := r.Evaluations[id]; !ok {
				return fmt.Errorf("repository %q references missing evaluation %q", key, id)
			}
		}
	}
	for key, e := range r.Evaluations {
		if key != e.EvaluationID || e.Status != "active" && e.Status != "withdrawn" || e.EvaluationConfig == nil || e.RawData == nil && r.SchemaVersion == 1 {
			return fmt.Errorf("invalid evaluation %q", key)
		}
	}
	return nil
}

// ResolveModelPath maps a server-authoritative model path to a repository and artifact.
func ResolveModelPath(modelPath string, roots []string) (repo, artifact string, err error) {
	p := strings.ReplaceAll(strings.TrimSpace(modelPath), "\\", "/")
	p = strings.TrimPrefix(p, "/")
	parts := strings.Split(p, "/")
	for _, x := range parts {
		if x == ".." || x == "." || x == "" {
			if x != "" {
				return "", "", fmt.Errorf("unsafe model path")
			}
		}
	}
	start := -1
	for _, root := range roots {
		rp := strings.Split(strings.Trim(strings.ReplaceAll(root, "\\", "/"), "/"), "/")
		for i := 0; i+len(rp) <= len(parts); i++ {
			if strings.Join(parts[i:i+len(rp)], "/") == strings.Join(rp, "/") {
				start = i + len(rp)
				break
			}
		}
		if start >= 0 {
			break
		}
	}
	if start < 0 {
		if len(parts) >= 3 && parts[0] == "models" {
			start = 1
		} else {
			return "", "", fmt.Errorf("model path has no unambiguous model root")
		}
	}
	if len(parts)-start < 3 {
		return "", "", fmt.Errorf("model path does not contain owner/repository/artifact")
	}
	owner, name := parts[start], parts[start+1]
	if !repoPart.MatchString(owner) || !repoPart.MatchString(name) {
		return "", "", fmt.Errorf("invalid repository in model path")
	}
	return owner + "/" + name, strings.Join(parts[start+2:], "/"), nil
}

var repoPart = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,95}$`)

// StableEvaluationID returns the content-independent identity hash for a score.
func StableEvaluationID(e Evaluation) string {
	v := map[string]any{"source_repository": e.SourceRepository, "source_type": e.SourceType, "source_locator": e.SourceLocator, "evaluated_model": e.EvaluatedModel, "evaluated_repository": e.EvaluatedRepository, "dataset_id": e.DatasetID, "dataset_revision": e.DatasetRevision, "task_id": e.TaskID, "dataset_config": e.DatasetConfig, "dataset_split": e.DatasetSplit, "metric_name": e.MetricName, "evaluation_config": e.EvaluationConfig, "evaluation_date": e.EvaluationDate}
	b, _ := json.Marshal(v)
	h := sha256.Sum256(b)
	return "eval_" + hex.EncodeToString(h[:])
}

// Sync discovers direct structured evaluations for the current inventory and atomically stores a registry.
func Sync(ctx context.Context, endpoint, destination string, client *http.Client, hub ModelInfoClient, now func() time.Time, modelRoots ...string) (*Registry, error) {
	return SyncWithProgress(ctx, endpoint, destination, client, hub, now, nil, modelRoots...)
}

// SyncWithProgress synchronizes the registry while reporting model and
// repository discovery as each unit of work begins or completes.
func SyncWithProgress(ctx context.Context, endpoint, destination string, client *http.Client, hub ModelInfoClient, now func() time.Time, progress ProgressFunc, modelRoots ...string) (*Registry, error) {
	return SyncWithOptions(ctx, endpoint, destination, client, hub, now, progress, SyncOptions{}, modelRoots...)
}

// SyncOptions limits discovery to one local alias and optionally prevents writes.
type SyncOptions struct {
	ModelID string
	DryRun  bool
	// AllowedFamilies contains canonical benchmark family names. Nil means
	// retain all discovered families for backwards compatibility.
	AllowedFamilies map[string]struct{}
}

// SyncWithOptions discovers evaluations with optional model selection and dry run.
func SyncWithOptions(ctx context.Context, endpoint, destination string, client *http.Client, hub ModelInfoClient, now func() time.Time, progress ProgressFunc, options SyncOptions, modelRoots ...string) (*Registry, error) {
	if hub == nil {
		return nil, errors.New("Hugging Face CLI client is required")
	}
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	if now == nil {
		now = time.Now
	}
	if !options.DryRun {
		if err := os.MkdirAll(filepath.Dir(destination), 0755); err != nil {
			return nil, fmt.Errorf("create registry directory: %w", err)
		}
		unlock, err := acquireLock(ctx, destination+".lock")
		if err != nil {
			return nil, err
		}
		defer unlock()
	}
	old, err := load(destination)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if old == nil {
		old = NewRegistry(now())
	}
	inv, err := fetchInventory(ctx, client, endpoint)
	if err != nil {
		return nil, err
	}
	if options.ModelID != "" {
		found := false
		for _, item := range inv {
			if item.ID == options.ModelID {
				inv = []inventoryItem{item}
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("local model alias %q not found in inventory", options.ModelID)
		}
	}
	result := *old
	result.Models = cloneModels(old.Models)
	result.Repositories = cloneRepos(old.Repositories)
	result.Evaluations = cloneEvals(old.Evaluations)
	if len(modelRoots) == 0 {
		modelRoots = []string{"models"}
	} else {
		modelRoots = append(modelRoots, "models")
	}
	seen := map[string]bool{}
	discoveryCache := map[string]discoveryResult{}
	currentModel := ""
	getDiscovery := func(repo string) discoveryResult {
		if cached, ok := discoveryCache[repo]; ok {
			return cached
		}
		if progress != nil {
			progress(Progress{Stage: "repository", Processed: len(seen), Total: len(inv), ModelID: currentModel, RepositoryID: repo})
		}
		refs, evaluations, edges, state, revision, discoverErr := discoverDetailed(ctx, hub, repo, now, options.AllowedFamilies)
		cached := discoveryResult{refs: refs, evals: evaluations, edges: edges, state: state, revision: revision, err: discoverErr}
		discoveryCache[repo] = cached
		if progress != nil {
			errorText := ""
			if discoverErr != nil {
				errorText = discoverErr.Error()
			}
			progress(Progress{Stage: "repository_complete", Processed: len(seen), Total: len(inv), ModelID: currentModel, RepositoryID: repo, SourceState: state, AcceptedMetrics: len(evaluations), Error: errorText})
		}
		return cached
	}
	for _, item := range inv {
		currentModel = item.ID
		if progress != nil {
			progress(Progress{Stage: "model_start", Processed: len(seen), Total: len(inv), ModelID: item.ID})
		}
		seen[item.ID] = true
		m := result.Models[item.ID]
		if m.ModelID == "" {
			m.ModelID = item.ID
			m.FirstDiscovered = now().UTC()
			m.BaseModels = []LineageEdge{}
			m.Lineage = []LineageEdge{}
			m.EvaluationRefs = []EvaluationRef{}
			m.HistoricalRefs = []EvaluationRef{}
			m.DiagnosticCodes = []string{}
		}
		if m.BaseModels == nil {
			m.BaseModels = []LineageEdge{}
		}
		if m.Lineage == nil {
			m.Lineage = []LineageEdge{}
		}
		if m.EvaluationRefs == nil {
			m.EvaluationRefs = []EvaluationRef{}
		}
		if m.HistoricalRefs == nil {
			m.HistoricalRefs = []EvaluationRef{}
		}
		if m.DiagnosticCodes == nil {
			m.DiagnosticCodes = []string{}
		}
		m.Active = true
		previous := m
		if previous.ModelPath != nil && *previous.ModelPath != item.Path && len(m.EvaluationRefs) > 0 {
			m.HistoricalRefs = append(m.HistoricalRefs, m.EvaluationRefs...)
			m.EvaluationRefs = []EvaluationRef{}
		}
		m.DiscoveryStatus = "complete"
		m.EvaluationStatus = "unresolved"
		m.DiagnosticCodes = []string{}
		if item.Path != "" {
			p := item.Path
			m.ModelPath = &p
			repo, artifact, e := ResolveModelPath(item.Path, modelRoots)
			if e == nil {
				if previous.RepositoryID != nil && *previous.RepositoryID != repo && len(m.EvaluationRefs) > 0 {
					m.HistoricalRefs = append(m.HistoricalRefs, m.EvaluationRefs...)
					m.EvaluationRefs = []EvaluationRef{}
				}
				m.RepositoryID = &repo
				m.ArtifactPath = &artifact
				if quant := modelmanager.DetectQuantization(artifact); quant != "" {
					m.Quantization = &quant
					if aliasQuant := modelmanager.DetectQuantization(item.ID); aliasQuant != "" && aliasQuant != quant {
						m.DiagnosticCodes = appendUnique(m.DiagnosticCodes, "alias_artifact_quantization_mismatch")
					}
				}
				card := "https://huggingface.co/" + url.PathEscape(strings.Split(repo, "/")[0]) + "/" + url.PathEscape(strings.Split(repo, "/")[1])
				m.ModelCardURL = &card
				cached := getDiscovery(repo)
				refs, evals, edges, fetchErr := cached.refs, cached.evals, cached.edges, cached.err
				if fetchErr != nil {
					m.DiscoveryStatus = "partial"
					m.DiagnosticCodes = []string{"source_unavailable"}
				} else {
					if cached.state != "complete" {
						m.DiscoveryStatus = "partial"
						m.DiagnosticCodes = appendUnique(m.DiagnosticCodes, "modern_api_"+cached.state)
					}
					m.BaseModels = edges
					m.Lineage = edges
					for id, e := range evals {
						if previousEval, ok := result.Evaluations[id]; ok {
							if sameEvaluationObservation(previousEval, e) {
								e = previousEval
							} else if !previousEval.FirstDiscovered.IsZero() {
								e.FirstDiscovered = previousEval.FirstDiscovered
							}
						}
						result.Evaluations[id] = e
					}
					m.EvaluationRefs = refs
					if len(refs) == 0 {
						inheritedRefs, inheritedEvals, lineage, incomplete := discoverAncestors(getDiscovery, repo, edges, 5)
						for id, e := range inheritedEvals {
							if previousEval, ok := result.Evaluations[id]; ok {
								if sameEvaluationObservation(previousEval, e) {
									e = previousEval
								} else if !previousEval.FirstDiscovered.IsZero() {
									e.FirstDiscovered = previousEval.FirstDiscovered
								}
							}
							result.Evaluations[id] = e
						}
						for _, edge := range lineage {
							m.Lineage = appendUniqueLineage(m.Lineage, edge)
						}
						for _, ref := range inheritedRefs {
							if cached.state != "complete" || incomplete {
								ref.Provisional = true
							}
							m.EvaluationRefs = append(m.EvaluationRefs, ref)
						}
						if incomplete {
							m.DiscoveryStatus = "partial"
							m.DiagnosticCodes = appendUnique(m.DiagnosticCodes, "lineage_incomplete")
						}
						for parent, parentResult := range discoveryCache {
							if parent != repo && parentResult.err == nil {
								upsertRepository(result.Repositories, parent, parentResult.evals, parentResult.state, parentResult.revision, now)
							}
						}
					}
					if len(m.EvaluationRefs) > 0 && len(refs) == 0 {
						m.EvaluationStatus = "inherited"
					} else if len(refs) > 0 {
						m.EvaluationStatus = "direct"
					} else if m.DiscoveryStatus == "complete" {
						m.EvaluationStatus = "unavailable"
					}
					upsertRepository(result.Repositories, repo, evals, cached.state, cached.revision, now)
					for _, edge := range m.Lineage {
						entry := result.Repositories[edge.Child]
						entry.BaseModels = appendUniqueLineage(entry.BaseModels, edge)
						result.Repositories[edge.Child] = entry
					}
				}
			} else {
				m.HistoricalRefs = append(m.HistoricalRefs, m.EvaluationRefs...)
				m.EvaluationRefs = []EvaluationRef{}
				m.RepositoryID, m.ArtifactPath, m.ModelCardURL = nil, nil, nil
				m.DiagnosticCodes = []string{"unresolved_model_path"}
				m.DiscoveryStatus = "partial"
			}
		} else {
			m.HistoricalRefs = append(m.HistoricalRefs, m.EvaluationRefs...)
			m.EvaluationRefs = []EvaluationRef{}
			m.RepositoryID, m.ArtifactPath, m.ModelCardURL = nil, nil, nil
			m.DiagnosticCodes = []string{"unresolved_model_path"}
			m.DiscoveryStatus = "partial"
		}
		if sameModelObservation(previous, m) && !previous.LastUpdated.IsZero() {
			m.LastUpdated = previous.LastUpdated
		} else {
			m.LastUpdated = now().UTC()
		}
		result.Models[item.ID] = m
		if progress != nil {
			repository := ""
			if m.RepositoryID != nil {
				repository = *m.RepositoryID
			}
			depth := 0
			for _, ref := range m.EvaluationRefs {
				if ref.LineageDepth != nil && *ref.LineageDepth > depth {
					depth = *ref.LineageDepth
				}
			}
			progress(Progress{Stage: "model_complete", Processed: len(seen), Total: len(inv), ModelID: item.ID, RepositoryID: repository, Status: m.EvaluationStatus, DiscoveryStatus: m.DiscoveryStatus, EvaluationCount: len(m.EvaluationRefs), LineageDepth: depth, DiagnosticCodes: append([]string(nil), m.DiagnosticCodes...)})
		}
	}
	// Reconcile evaluation lifecycle fields after all direct and inherited
	// observations have been merged. This final pass prevents a source that was
	// visited through multiple aliases from churning an unchanged observation.
	for id, evaluation := range result.Evaluations {
		if previous, ok := old.Evaluations[id]; ok {
			if sameEvaluationObservation(previous, evaluation) {
				result.Evaluations[id] = previous
			} else if !previous.FirstDiscovered.IsZero() {
				evaluation.FirstDiscovered = previous.FirstDiscovered
				result.Evaluations[id] = evaluation
			}
		}
	}
	for id, m := range result.Models {
		if !seen[id] && options.ModelID == "" {
			wasActive := m.Active
			m.Active = false
			if wasActive {
				m.LastUpdated = now().UTC()
			}
			result.Models[id] = m
		}
	}
	if options.AllowedFamilies != nil && options.ModelID == "" {
		pruneExcludedEvaluations(&result)
	}
	if err := result.Validate(); err != nil {
		return nil, err
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	oldComparable, newComparable := *old, result
	oldComparable.Metadata.LastUpdated, newComparable.Metadata.LastUpdated = time.Time{}, time.Time{}
	// Raw source payloads are intentionally not persisted by the compact v2
	// writer. Exclude them from lifecycle comparison as well, otherwise every
	// refresh would look changed in memory even when the durable registry is
	// identical.
	oldComparable.Evaluations = cloneEvals(old.Evaluations)
	newComparable.Evaluations = cloneEvals(result.Evaluations)
	for id := range oldComparable.Evaluations {
		evaluation := oldComparable.Evaluations[id]
		evaluation.RawData = nil
		oldComparable.Evaluations[id] = evaluation
	}
	for id := range newComparable.Evaluations {
		evaluation := newComparable.Evaluations[id]
		evaluation.RawData = nil
		newComparable.Evaluations[id] = evaluation
	}
	if !sameDurableRegistry(&oldComparable, &newComparable) {
		result.Metadata.LastUpdated = now().UTC()
	}
	if (old.MigratedFromV1 || old.CatalogChanged) && !options.DryRun {
		result.Metadata.LastUpdated = now().UTC()
	}
	if !options.DryRun {
		if err := store(destination, &result); err != nil {
			return nil, err
		}
	}
	return &result, nil
}

func sameDurableRegistry(a, b *Registry) bool {
	left, leftErr := encodeRegistryV2(a)
	right, rightErr := encodeRegistryV2(b)
	if leftErr == nil && rightErr == nil {
		var leftDoc, rightDoc map[string]any
		if json.Unmarshal(left, &leftDoc) == nil && json.Unmarshal(right, &rightDoc) == nil {
			if metadata, ok := leftDoc["metadata"].(map[string]any); ok {
				delete(metadata, "last_updated")
			}
			if metadata, ok := rightDoc["metadata"].(map[string]any); ok {
				delete(metadata, "last_updated")
			}
			left, _ = json.Marshal(leftDoc)
			right, _ = json.Marshal(rightDoc)
			return bytes.Equal(left, right)
		}
	}
	return reflect.DeepEqual(a, b)
}

// InspectRepository collects one Hub repository without reading or writing a registry.
func InspectRepository(ctx context.Context, hub ModelInfoClient, repositoryID string) ([]EvaluationRef, map[string]Evaluation, []LineageEdge, error) {
	return InspectRepositoryWithOptions(ctx, hub, repositoryID, nil)
}

// InspectRepositoryWithOptions collects one repository using the same
// configured benchmark-family filtering as a full synchronization.
func InspectRepositoryWithOptions(ctx context.Context, hub ModelInfoClient, repositoryID string, allowedFamilies map[string]struct{}) ([]EvaluationRef, map[string]Evaluation, []LineageEdge, error) {
	refs, evaluations, edges, _, _, err := discoverDetailed(ctx, hub, repositoryID, time.Now, allowedFamilies)
	return refs, evaluations, edges, err
}

type lineageNode struct {
	repository string
	depth      int
	path       []string
}

func discoverAncestors(fetch func(string) discoveryResult, local string, roots []LineageEdge, maxDepth int) ([]EvaluationRef, map[string]Evaluation, []LineageEdge, bool) {
	frontier := make([]lineageNode, 0, len(roots))
	for _, edge := range roots {
		frontier = append(frontier, lineageNode{repository: edge.Parent, depth: 1, path: []string{local, edge.Parent}})
	}
	allEvaluations := map[string]Evaluation{}
	allEdges := append([]LineageEdge{}, roots...)
	refs := []EvaluationRef{}
	incomplete := false
	repositories := map[string]bool{local: true}
	pathsByRepository := map[string]int{}
	for len(frontier) > 0 {
		sort.Slice(frontier, func(i, j int) bool {
			if frontier[i].depth != frontier[j].depth {
				return frontier[i].depth < frontier[j].depth
			}
			return strings.Join(frontier[i].path, "/") < strings.Join(frontier[j].path, "/")
		})
		next := []lineageNode{}
		foundAtLevel := false
		for _, node := range frontier {
			if node.depth > maxDepth || len(repositories) >= 64 {
				incomplete = true
				continue
			}
			result := fetch(node.repository)
			if result.err != nil {
				incomplete = true
				continue
			}
			if result.state != "complete" && len(result.refs) == 0 {
				incomplete = true
			}
			repositories[node.repository] = true
			pathsByRepository[node.repository]++
			for id, evaluation := range result.evals {
				allEvaluations[id] = evaluation
			}
			if len(result.refs) > 0 {
				foundAtLevel = true
				for _, ref := range result.refs {
					ref.Attribution = "inherited_base"
					ref.ExactModel = ptr(false)
					ref.IsBaseModel = ptr(true)
					ref.LineageDepth = ptr(node.depth)
					ref.LineagePaths = [][]string{append([]string{}, node.path...)}
					ref.Evidence = map[string]any{"kind": "declared_parent", "description": "Evaluation found on a declared ancestor"}
					refs = append(refs, ref)
				}
			}
			if foundAtLevel || node.depth >= maxDepth {
				if node.depth >= maxDepth && len(result.refs) == 0 {
					incomplete = true
				}
				continue
			}
			for _, edge := range result.edges {
				if containsString(node.path, edge.Parent) {
					incomplete = true
					continue
				}
				if len(repositories) >= 64 || pathsByRepository[edge.Parent] >= 16 {
					incomplete = true
					continue
				}
				allEdges = appendUniqueLineage(allEdges, edge)
				next = append(next, lineageNode{repository: edge.Parent, depth: node.depth + 1, path: append(append([]string{}, node.path...), edge.Parent)})
			}
		}
		if foundAtLevel {
			return refs, allEvaluations, allEdges, incomplete
		}
		frontier = next
	}
	return refs, allEvaluations, allEdges, incomplete
}

func appendUniqueLineage(edges []LineageEdge, wanted LineageEdge) []LineageEdge {
	for _, edge := range edges {
		if edge == wanted {
			return edges
		}
	}
	return append(edges, wanted)
}
func containsString(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}

type inventoryItem struct {
	ID   string
	Path string
}

func fetchInventory(ctx context.Context, c *http.Client, endpoint string) ([]inventoryItem, error) {
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(endpoint, "/")+"/v1/models", http.NoBody)
	if e != nil {
		return nil, e
	}
	resp, e := c.Do(req)
	if e != nil {
		return nil, e
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("inventory request returned %s", resp.Status)
	}
	var v struct {
		Data []map[string]any `json:"data"`
	}
	body, readErr := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if readErr != nil {
		return nil, readErr
	}
	if e = json.Unmarshal(body, &v); e != nil {
		var raw []map[string]any
		if arrayErr := json.Unmarshal(body, &raw); arrayErr != nil {
			return nil, fmt.Errorf("malformed inventory: %w", e)
		}
		v.Data = raw
	}
	if v.Data == nil {
		return nil, fmt.Errorf("malformed inventory: %w", e)
	}
	out := make([]inventoryItem, 0, len(v.Data))
	seen := map[string]bool{}
	for _, x := range v.Data {
		id, _ := x["id"].(string)
		if id == "" {
			return nil, errors.New("inventory model is missing id")
		}
		if seen[id] {
			return nil, fmt.Errorf("duplicate inventory model %q", id)
		}
		seen[id] = true
		path := findPath(x)
		out = append(out, inventoryItem{ID: id, Path: path})
	}
	return out, nil
}

func findPath(value any) string {
	if m, ok := value.(map[string]any); ok {
		for _, key := range []string{"path", "model_path", "modelPath"} {
			if p, ok := m[key].(string); ok && strings.TrimSpace(p) != "" {
				return p
			}
		}
		if status, ok := m["status"].(map[string]any); ok {
			if args, ok := status["args"].([]any); ok {
				for i, arg := range args {
					if arg == "--model" && i+1 < len(args) {
						if p, ok := args[i+1].(string); ok && strings.TrimSpace(p) != "" {
							return p
						}
					}
				}
			}
			if preset, ok := status["preset"].(string); ok {
				for _, line := range strings.Split(preset, "\n") {
					key, value, found := strings.Cut(strings.TrimSpace(line), "=")
					if !found || strings.TrimSpace(key) != "model" {
						continue
					}
					path := strings.TrimSpace(value)
					if len(path) >= 2 && ((path[0] == '"' && path[len(path)-1] == '"') || (path[0] == '\'' && path[len(path)-1] == '\'')) {
						path = path[1 : len(path)-1]
					}
					if path != "" {
						return path
					}
				}
			}
		}
		for _, child := range m {
			if p := findPath(child); p != "" {
				return p
			}
		}
	}
	if values, ok := value.([]any); ok {
		for _, child := range values {
			if p := findPath(child); p != "" {
				return p
			}
		}
	}
	return ""
}

func discover(ctx context.Context, client ModelInfoClient, repo string, now func() time.Time) ([]EvaluationRef, map[string]Evaluation, []LineageEdge, error) {
	refs, evaluations, edges, _, _, err := discoverDetailed(ctx, client, repo, now)
	return refs, evaluations, edges, err
}

func discoverDetailed(ctx context.Context, client ModelInfoClient, repo string, now func() time.Time, allowedFamilies ...map[string]struct{}) ([]EvaluationRef, map[string]Evaluation, []LineageEdge, string, string, error) {
	raw, err := client.ModelInfo(ctx, repo, []string{"evalResults", "cardData", "baseModels", "model-index"})
	if err != nil {
		return nil, nil, nil, "error", "", err
	}
	revision := stringValue(raw["sha"])
	modernState := "complete"
	if state, ok := raw["_eval_results_state"].(string); ok {
		modernState = state
	}
	out := map[string]Evaluation{}
	edges := parseBaseModels(raw, repo)
	modernResults := map[string]Evaluation{}
	modernStats := parseModernSource(raw, repo, now, modernResults, "modern_api")
	if modernStats.rejected > 0 && modernState == "complete" {
		modernState = "partial_invalid_entries"
	}
	for id, evaluation := range modernResults {
		out[id] = evaluation
	}
	parseLegacy(raw, repo, now, out)
	if len(modernResults) == 0 {
		if structured, ok := client.(StructuredEvaluationClient); ok {
			revision := stringValue(raw["sha"])
			fallback, fallbackErr := structured.EvaluationMetadata(ctx, repo, revision)
			if fallbackErr != nil {
				return nil, nil, nil, modernState, revision, fmt.Errorf("fetch structured evaluation files for %s: %w", repo, fallbackErr)
			}
			if fallback == nil {
				return nil, nil, nil, modernState, revision, fmt.Errorf("structured evaluation files for %s returned no snapshot", repo)
			}
			if fallbackErr == nil && fallback != nil {
				mergeMetadata(raw, fallback)
				edges = parseBaseModels(raw, repo)
				parseModernSource(fallback, repo, now, out, "modern_yaml")
				parseLegacy(fallback, repo, now, out)
			}
		}
	}
	var allowed map[string]struct{}
	if len(allowedFamilies) > 0 {
		allowed = allowedFamilies[0]
	}
	out = filterEvaluationMap(out, allowed)
	refs := make([]EvaluationRef, 0, len(out))
	for id, e := range out {
		idcopy := repo
		base := false
		refs = append(refs, EvaluationRef{EvaluationID: id, Attribution: "direct_repository", ExactModel: nil, IsBaseModel: &base, EvaluatedRepository: &idcopy, LineageDepth: ptr(0), LineagePaths: [][]string{{repo}}, Evidence: map[string]any{"source": e.SourceType}})
	}
	sort.Slice(refs, func(i, j int) bool { return refs[i].EvaluationID < refs[j].EvaluationID })
	return refs, out, edges, modernState, revision, nil
}

func mergeMetadata(destination, supplement map[string]any) {
	for _, key := range []string{"eval_results", "evalResults", "model_index", "model-index", "card_data", "cardData", "base_models", "baseModels"} {
		if value, ok := supplement[key]; ok {
			destination[key] = value
		}
	}
}

func stringValue(value any) string {
	if value, ok := value.(string); ok {
		return value
	}
	return ""
}

func mapField(value map[string]any, key string) map[string]any {
	field, _ := value[key].(map[string]any)
	return field
}

func firstString(value map[string]any, keys ...string) string {
	for _, key := range keys {
		if field, ok := value[key].(string); ok && strings.TrimSpace(field) != "" {
			return strings.TrimSpace(field)
		}
	}
	return ""
}

func shortHash(value string) string {
	digest := sha256.Sum256([]byte(value))
	return hex.EncodeToString(digest[:8])
}

func parseBaseModels(raw map[string]any, child string) []LineageEdge {
	value, ok := raw["base_models"]
	if !ok {
		value, ok = raw["baseModels"]
	}
	relationship := "unknown"
	if baseModels, isMap := value.(map[string]any); isMap {
		if declared, ok := baseModels["relation"].(string); ok {
			switch declared {
			case "quantized", "finetune", "merge", "adapter":
				relationship = declared
			}
		}
		value, ok = baseModels["models"]
	}
	if !ok {
		value, ok = raw["base_model"]
	}
	if !ok {
		cardData, _ := raw["cardData"].(map[string]any)
		if cardData == nil {
			cardData, _ = raw["card_data"].(map[string]any)
		}
		value = cardData["base_model"]
	}
	var parents []string
	switch x := value.(type) {
	case string:
		parents = []string{x}
	case []any:
		for _, item := range x {
			if s, ok := item.(string); ok {
				parents = append(parents, s)
			} else if model, ok := item.(map[string]any); ok {
				for _, key := range []string{"id", "modelId", "model_id"} {
					if s, ok := model[key].(string); ok && s != "" {
						parents = append(parents, s)
						break
					}
				}
			}
		}
	}
	result := make([]LineageEdge, 0, len(parents))
	for _, parent := range parents {
		if strings.Count(parent, "/") == 1 && !strings.ContainsAny(parent, "\\?#") {
			result = append(result, LineageEdge{Child: child, Parent: parent, Relationship: relationship, Evidence: "base_model"})
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Parent < result[j].Parent })
	return result
}
func parseModern(raw map[string]any, repo string, now func() time.Time, out map[string]Evaluation) {
	parseModernSource(raw, repo, now, out, "modern_api")
}

type modernParseStats struct {
	raw      int
	accepted int
	rejected int
}

func parseModernSource(raw map[string]any, repo string, now func() time.Time, out map[string]Evaluation, sourceType string) modernParseStats {
	stats := modernParseStats{}
	v, ok := raw["evalResults"]
	if !ok {
		v, ok = raw["eval_results"]
	}
	if !ok {
		return stats
	}
	arr, ok := v.([]any)
	if !ok {
		return stats
	}
	stats.raw = len(arr)
	for _, x := range arr {
		outer, ok := x.(map[string]any)
		if !ok {
			stats.rejected++
			continue
		}
		if _, hasError := outer["error"]; hasError {
			stats.rejected++
			continue
		}
		m := outer
		if wrapped, exists := outer["data"]; exists {
			m, ok = wrapped.(map[string]any)
			if !ok {
				stats.rejected++
				continue
			}
		}
		d, _ := m["dataset"].(map[string]any)
		id, _ := d["id"].(string)
		if id == "" {
			id, _ = d["name"].(string)
		}
		if id == "" {
			stats.rejected++
			continue
		}
		locator := firstString(outer, "filename", "submissionId", "pullRequest")
		if locator == "" {
			if pr, ok := outer["pullRequest"].(json.Number); ok {
				locator = "pr:" + pr.String()
			} else if pr, ok := outer["pullRequest"].(float64); ok {
				locator = fmt.Sprintf("pr:%g", pr)
			}
		}
		if locator == "" {
			locator = id
		}
		e := Evaluation{SourceRepository: repo, SourceType: sourceType, SourceLocator: locator, SourceURL: "https://huggingface.co/" + repo, DatasetID: id, DatasetRevision: stringPtr(firstString(d, "revision")), TaskID: stringPtr(firstString(d, "task_id")), EvaluationConfig: map[string]any{}, RawData: redactMap(outer), Status: "active", FirstDiscovered: now().UTC(), LastUpdated: now().UTC()}
		if verified, ok := outer["verified"].(bool); ok {
			e.Verified = &verified
		}
		e.PullRequest = stringPtr(firstString(outer, "pullRequest"))
		if *e.PullRequest == "" {
			if pr, ok := outer["pullRequest"].(json.Number); ok {
				e.PullRequest = stringPtr(pr.String())
			} else if pr, ok := outer["pullRequest"].(float64); ok {
				e.PullRequest = stringPtr(fmt.Sprintf("%g", pr))
			}
		}
		e.DatasetName = stringPtr(firstString(d, "name", "id"))
		if e.TaskID == nil {
			e.TaskID = stringPtr(firstString(mapField(m, "task"), "id", "name", "type", "task_id"))
		}
		if metric := mapField(m, "metric"); metric != nil {
			e.MetricName = stringPtr(firstString(metric, "name", "type", "id"))
			e.MetricValue = metric["value"]
		}
		for _, k := range []string{"value", "score"} {
			if n, ok := m[k].(json.Number); ok {
				e.MetricValue = n
				break
			}
			if n, ok := m[k].(float64); ok {
				e.MetricValue = n
				break
			}
		}
		if e.MetricValue == nil {
			e.MetricValue = m["value"]
		}
		if e.MetricValue == nil {
			e.MetricValue = m["score"]
		}
		if e.MetricValue == nil {
			stats.rejected++
			continue
		}
		switch e.MetricValue.(type) {
		case json.Number, float64, string:
		default:
			stats.rejected++
			continue
		}
		e.Evaluator = stringPtr(firstString(m, "source_user", "evaluator", "author"))
		if source := mapField(m, "source"); source != nil {
			e.SourceURL = firstString(source, "url")
			e.Evaluator = stringPtr(firstString(source, "name", "user"))
		}
		e.EvaluationDate = stringPtr(firstString(m, "date"))
		e.Notes = stringPtr(firstString(m, "notes", "comment"))
		e.EvaluationID = StableEvaluationID(e)
		populateSourceExtras(&e)
		populateSubmissionURL(&e)
		resetCatalogDerived(&e)
		enrichEvaluation(&e)
		normalizeEvaluationOptional(&e)
		e.BenchmarkFamily = CanonicalBenchmarkFamily(e)
		e.ContentHash = contentHash(e)
		out[e.EvaluationID] = e
		stats.accepted++
	}
	return stats
}
func parseLegacy(raw map[string]any, repo string, now func() time.Time, out map[string]Evaluation) {
	var mi []any
	cardData, ok := raw["cardData"].(map[string]any)
	if !ok {
		cardData, ok = raw["card_data"].(map[string]any)
	}
	if ok {
		mi, _ = cardData["model-index"].([]any)
		if mi == nil {
			mi, _ = cardData["model_index"].([]any)
		}
	}
	if mi == nil {
		mi, _ = raw["model-index"].([]any)
	}
	if mi == nil {
		mi, _ = raw["model_index"].([]any)
	}
	if mi == nil {
		return
	}
	for _, x := range mi {
		mm, ok := x.(map[string]any)
		if !ok {
			continue
		}
		modelName := firstString(mm, "name", "model_name", "modelName")
		rs, _ := mm["results"].([]any)
		for _, r := range rs {
			rm, ok := r.(map[string]any)
			if !ok {
				continue
			}
			d, _ := rm["dataset"].(map[string]any)
			task := mapField(rm, "task")
			met, _ := rm["metrics"].([]any)
			for _, z := range met {
				mt, ok := z.(map[string]any)
				if !ok {
					continue
				}
				datasetLabel := firstString(d, "id", "name", "type")
				if datasetLabel == "" {
					continue
				}
				datasetID := datasetLabel
				if _, hasID := d["id"]; !hasID {
					datasetID = "legacy:" + shortHash(datasetLabel)
				}
				e := Evaluation{SourceRepository: repo, SourceType: "legacy_model_index", SourceLocator: datasetID, SourceURL: "https://huggingface.co/" + repo, DatasetID: datasetID, DatasetName: stringPtr(datasetLabel), EvaluatedModel: stringPtr(modelName), TaskID: stringPtr(firstString(task, "id", "type", "name")), EvaluationConfig: map[string]any{}, RawData: redactMap(rm), Status: "active", FirstDiscovered: now().UTC(), LastUpdated: now().UTC()}
				e.MetricName = stringPtr(firstString(mt, "name", "type", "id"))
				e.MetricValue = mt["value"]
				if e.MetricValue == nil {
					e.MetricValue = mt["score"]
				}
				e.MetricUnit = stringPtr(firstString(mt, "unit", "metric_unit"))
				if verified, ok := mt["verified"].(bool); ok {
					e.Verified = &verified
				}
				if source := mapField(rm, "source"); source != nil {
					e.SourceURL = firstString(source, "url")
					e.Evaluator = stringPtr(firstString(source, "name", "user"))
				}
				e.EvaluationID = StableEvaluationID(e)
				populateSourceExtras(&e)
				populateSubmissionURL(&e)
				resetCatalogDerived(&e)
				enrichEvaluation(&e)
				normalizeEvaluationOptional(&e)
				e.BenchmarkFamily = CanonicalBenchmarkFamily(e)
				e.ContentHash = contentHash(e)
				out[e.EvaluationID] = e
			}
		}
	}
}
func contentHash(e Evaluation) string {
	e.ContentHash = ""
	e.FirstDiscovered = time.Time{}
	e.LastUpdated = time.Time{}
	e.RawData = nil
	b, _ := json.Marshal(e)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
func redact(v any) any {
	switch x := v.(type) {
	case map[string]any:
		o := map[string]any{}
		for k, v := range x {
			lk := strings.ToLower(k)
			if strings.Contains(lk, "token") || strings.Contains(lk, "secret") || strings.Contains(lk, "authorization") || strings.Contains(lk, "password") {
				continue
			}
			o[k] = redact(v)
		}
		return o
	case []any:
		o := make([]any, len(x))
		for i, v := range x {
			o[i] = redact(v)
		}
		return o
	default:
		return v
	}
}

func redactMap(v map[string]any) map[string]any {
	value, _ := redact(v).(map[string]any)
	return value
}
func load(path string) (*Registry, error) {
	b, e := os.ReadFile(path)
	if e != nil {
		return nil, e
	}
	return decodeRegistry(b)
}

// Load reads and validates either supported registry version without writing.
func Load(path string) (*Registry, error) {
	return load(path)
}

// Migrate converts a validated v1 registry to v2 without contacting the Hub.
func Migrate(ctx context.Context, path string, now func() time.Time) (*Registry, error) {
	if now == nil {
		now = time.Now
	}
	unlock, err := acquireLock(ctx, path+".lock")
	if err != nil {
		return nil, err
	}
	defer unlock()
	r, err := load(path)
	if err != nil {
		return nil, err
	}
	if !r.MigratedFromV1 && !r.CatalogChanged {
		return r, nil
	}
	r.Metadata.LastUpdated = now().UTC()
	r.MigratedFromV1 = false
	r.CatalogChanged = false
	if err := r.Validate(); err != nil {
		return nil, err
	}
	if err := store(path, r); err != nil {
		return nil, err
	}
	return r, nil
}
func store(path string, r *Registry) error {
	if e := os.MkdirAll(filepath.Dir(path), 0755); e != nil {
		return e
	}
	b, err := encodeRegistryV2(r)
	if err != nil {
		return err
	}
	b = append(b, '\n')
	if existing, readErr := os.ReadFile(path); readErr == nil && bytes.Equal(existing, b) {
		return nil
	}
	tmp, e := os.CreateTemp(filepath.Dir(path), ".model_evals-*")
	if e != nil {
		return e
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, e = tmp.Write(b); e == nil {
		e = tmp.Sync()
	}
	if ce := tmp.Close(); e == nil {
		e = ce
	}
	if e != nil {
		return e
	}
	return os.Rename(name, path)
}
func cloneModels(v map[string]Model) map[string]Model {
	o := map[string]Model{}
	for k, x := range v {
		o[k] = x
	}
	return o
}
func cloneRepos(v map[string]Repository) map[string]Repository {
	o := map[string]Repository{}
	for k, x := range v {
		states := make(map[string]string, len(x.SourceStates))
		for source, state := range x.SourceStates {
			states[source] = state
		}
		x.SourceStates = states
		x.BaseModels = append([]LineageEdge{}, x.BaseModels...)
		x.EvaluationIDs = append([]string{}, x.EvaluationIDs...)
		o[k] = x
	}
	return o
}
func cloneEvals(v map[string]Evaluation) map[string]Evaluation {
	o := map[string]Evaluation{}
	for k, x := range v {
		o[k] = x
	}
	return o
}

func upsertRepository(repositories map[string]Repository, repositoryID string, evaluations map[string]Evaluation, modernState, revision string, now func() time.Time) {
	repository := repositories[repositoryID]
	previous := repository
	if repository.RepositoryID == "" {
		repository.RepositoryID = repositoryID
		repository.ModelCardURL = "https://huggingface.co/" + repositoryID
		repository.BaseModels = []LineageEdge{}
		repository.EvaluationIDs = []string{}
		repository.FirstDiscovered = now().UTC()
	}
	if repository.SourceStates == nil {
		repository.SourceStates = map[string]string{}
	}
	if modernState == "" {
		modernState = "unknown"
	}
	repository.SourceStates["modern_api"] = modernState
	legacyState := "unknown"
	yamlState := "not_attempted"
	if modernState != "complete" {
		yamlState = "partial_main_branch"
	}
	for _, evaluation := range evaluations {
		if evaluation.SourceType == "legacy_model_index" {
			legacyState = "complete"
		}
		if evaluation.SourceType == "modern_yaml" {
			yamlState = "partial_main_branch"
		}
	}
	repository.SourceStates["legacy_model_index"] = legacyState
	repository.SourceStates["evaluation_yaml"] = yamlState
	if revision != "" {
		repository.Revision = &revision
	}
	for id := range evaluations {
		repository.EvaluationIDs = appendUnique(repository.EvaluationIDs, id)
	}
	sort.Strings(repository.EvaluationIDs)
	if previous.RepositoryID == "" || !sameRepositoryObservation(previous, repository) {
		repository.LastUpdated = now().UTC()
	}
	repositories[repositoryID] = repository
}

func sameRepositoryObservation(a, b Repository) bool {
	a.LastUpdated = time.Time{}
	b.LastUpdated = time.Time{}
	return reflect.DeepEqual(a, b)
}
func appendUnique(a []string, s string) []string {
	for _, x := range a {
		if x == s {
			return a
		}
	}
	return append(a, s)
}
func ptr[T any](v T) *T { return &v }
func stringPtr(v any) *string {
	if s, ok := v.(string); ok {
		return &s
	}
	return nil
}

func sameModelObservation(a, b Model) bool {
	a.LastUpdated = time.Time{}
	b.LastUpdated = time.Time{}
	return reflect.DeepEqual(a, b)
}

// sameEvaluationObservation compares the durable observation rather than
// trusting a persisted hash. This matters when a registry was decoded from a
// different JSON number representation (for example json.Number versus a
// float64) or was produced by an older schema version.
func sameEvaluationObservation(a, b Evaluation) bool {
	// Catalog fields are derived metadata. A source may omit them on a later
	// fetch even though the underlying score is unchanged; they must not cause
	// lifecycle timestamps to churn.
	for _, evaluation := range []*Evaluation{&a, &b} {
		evaluation.MetricUnit = nil
		evaluation.MetricDirection = nil
		evaluation.MetricMin = nil
		evaluation.MetricMax = nil
		evaluation.MetricRuleID = nil
		evaluation.MetadataIssue = ""
		evaluation.ProtocolSignature = nil
	}
	return contentHash(a) == contentHash(b)
}

func acquireLock(ctx context.Context, path string) (func(), error) {
	for {
		file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err == nil {
			_ = file.Close()
			return func() { _ = os.Remove(path) }, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return nil, fmt.Errorf("acquire registry lock: %w", err)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(25 * time.Millisecond):
		}
	}
}
