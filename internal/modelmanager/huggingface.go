// Package modelmanager provides model search, download, verification, and runtime management.
package modelmanager

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// SearchResult is a stable project-owned representation of a Hub repository.
// SearchResult is an exported type in this package's public data model.
type SearchResult struct {
	// SchemaVersion stores the value represented by this member.
	SchemaVersion int `json:"schemaVersion"`
	// ID stores the value represented by this member.
	ID string `json:"id"`
	// Revision stores the value represented by this member.
	Revision string `json:"revision,omitempty"`
	// Provider stores the value represented by this member.
	Provider string `json:"provider"`
	// Downloads stores the value represented by this member.
	Downloads int64 `json:"downloads"`
	// Likes stores the value represented by this member.
	Likes int64 `json:"likes"`
	// LastModified stores the value represented by this member.
	LastModified time.Time `json:"lastModified,omitempty"`
	// Gated stores the value represented by this member.
	Gated bool `json:"gated"`
	// Private stores the value represented by this member.
	Private bool `json:"private"`
}

// HubClient abstracts Hugging Face access for deterministic tests.
// HubClient is an exported type in this package's public data model.
type HubClient interface {
	Search(ctx context.Context, query string, limit int, provider string) ([]SearchResult, error)
	ListFiles(ctx context.Context, modelID string) (revision string, files []ModelFile, err error)
}

// ModelFile describes one exact repository artifact.
// ModelFile is an exported type in this package's public data model.
type ModelFile struct {
	// Path stores the value represented by this member.
	Path string `json:"path"`
	// Size stores the value represented by this member.
	Size int64 `json:"sizeBytes"`
	// ETag stores the value represented by this member.
	ETag string `json:"etag,omitempty"`
	// LFSOID stores the value represented by this member.
	LFSOID string `json:"lfsOid,omitempty"`
	// Quantization stores the value represented by this member.
	Quantization string `json:"quantization,omitempty"`
}

// HFCLIClient invokes the modern Hugging Face hf executable.
// HFCLIClient is an exported type in this package's public data model.
type HFCLIClient struct {
	// Path stores the value represented by this member.
	Path string
	// HTTPClient stores the value represented by this member.
	HTTPClient *http.Client
	// APIBaseURL stores the value represented by this member.
	APIBaseURL string
	// Token stores the value represented by this member.
	Token string
}

// NewHFCLIClient locates hf and returns actionable installation guidance.
func NewHFCLIClient(configuredToken ...string) (*HFCLIClient, error) {
	path, err := exec.LookPath("hf")
	if err != nil {
		path, err = exec.LookPath("huggingface-cli")
	}
	if err != nil {
		return nil, errors.New("Hugging Face CLI was not found; install it with 'pip install -U \"huggingface_hub[cli]\"' and ensure hf or huggingface-cli is on PATH")
	}
	token := ""
	if len(configuredToken) > 0 {
		token = strings.TrimSpace(configuredToken[0])
	}
	return &HFCLIClient{Path: path, HTTPClient: http.DefaultClient, APIBaseURL: "https://huggingface.co", Token: token}, nil
}

// commandEnv performs the internal operation described by its signature.
func (c *HFCLIClient) commandEnv() []string {
	return commandEnvWithToken(c.Token)
}

// commandEnvWithToken performs the internal operation described by its signature.
func commandEnvWithToken(token string) []string {
	env := os.Environ()
	if token == "" {
		return env
	}
	for i, value := range env {
		if strings.HasPrefix(value, "HF_TOKEN=") {
			env[i] = "HF_TOKEN=" + token
			return env
		}
	}
	return append(env, "HF_TOKEN="+token)
}

// authToken performs the internal operation described by its signature.
func (c *HFCLIClient) authToken() string {
	if c.Token != "" {
		return c.Token
	}
	return os.Getenv("HF_TOKEN")
}

// hubModel is an internal data type used by this package.
type hubModel struct {
	// ID stores the value represented by this member.
	ID string `json:"id"`
	// ModelID stores the value represented by this member.
	ModelID string `json:"modelId"`
	// SHA stores the value represented by this member.
	SHA string `json:"sha"`
	// Author stores the value represented by this member.
	Author string `json:"author"`
	// Downloads stores the value represented by this member.
	Downloads int64 `json:"downloads"`
	// Likes stores the value represented by this member.
	Likes int64 `json:"likes"`
	// LastModified stores the value represented by this member.
	LastModified time.Time `json:"lastModified"`
	// Gated stores the value represented by this member.
	Gated any `json:"gated"`
	// Private stores the value represented by this member.
	Private bool `json:"private"`
	// Siblings stores the value represented by this member.
	Siblings []struct {
		RFilename string `json:"rfilename"`
		Path      string `json:"path"`
		Size      int64  `json:"size"`
		ETag      string `json:"etag"`
		LFS       *struct {
			OID  string `json:"oid"`
			Size int64  `json:"size"`
		} `json:"lfs"`
	} `json:"siblings"`
}

// ListFiles returns the immutable revision and downloadable files for modelID.
func (c *HFCLIClient) ListFiles(ctx context.Context, modelID string) (string, []ModelFile, error) {
	cmd := exec.CommandContext(ctx, c.Path, "models", "info", modelID, "--format", "json")
	cmd.Env = c.commandEnv()
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return "", nil, ctx.Err()
		}
		if unsupportedModelsCommand(stderr.String()) {
			return c.listFilesAPI(ctx, modelID)
		}
		return "", nil, fmt.Errorf("hf model info failed: %s", sanitizeDiagnostic(stderr.String()))
	}
	var raw hubModel
	if err := json.Unmarshal(stdout.Bytes(), &raw); err != nil {
		return "", nil, fmt.Errorf("decode hf model info JSON: %w", err)
	}
	if raw.SHA == "" {
		return "", nil, errors.New("decode hf model info JSON: missing immutable revision")
	}
	files := make([]ModelFile, 0, len(raw.Siblings))
	for _, entry := range raw.Siblings {
		path := entry.RFilename
		if path == "" {
			path = entry.Path
		}
		if path == "" {
			continue
		}
		size := entry.Size
		oid := ""
		if entry.LFS != nil {
			oid = entry.LFS.OID
			if size == 0 {
				size = entry.LFS.Size
			}
		}
		files = append(files, ModelFile{Path: path, Size: size, ETag: entry.ETag, LFSOID: oid, Quantization: DetectQuantization(path)})
	}
	return raw.SHA, files, nil
}

// ModelInfo returns model metadata from the Hub using the hf CLI.
func (c *HFCLIClient) ModelInfo(ctx context.Context, modelID string, properties []string) (map[string]any, error) {
	args := []string{"models", "info", modelID}
	if len(properties) > 0 {
		args = append(args, "--expand", strings.Join(properties, ","))
	}
	args = append(args, "--format", "json")
	cmd := exec.CommandContext(ctx, c.Path, args...)
	cmd.Env = c.commandEnv()
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if unsupportedModelsCommand(stderr.String()) {
			return c.downloadModelInfo(ctx, modelID, "")
		}
		return nil, fmt.Errorf("hf model info failed: %s", sanitizeDiagnostic(stderr.String()))
	}
	var raw map[string]any
	decoder := json.NewDecoder(&stdout)
	decoder.UseNumber()
	if err := decoder.Decode(&raw); err != nil {
		return nil, fmt.Errorf("decode hf model info JSON: %w", err)
	}
	if raw == nil {
		return nil, errors.New("decode hf model info JSON: expected an object")
	}
	// The CLI serializes evalResults through the SDK's flat, snake_case model.
	// Fetch the wire result as well to retain submission and verification data.
	for _, property := range properties {
		if property == "evalResults" {
			wire, err := c.modelEvalResultsAPI(ctx, modelID)
			if err != nil {
				return nil, fmt.Errorf("fetch raw evaluation results for %s: %w", modelID, err)
			}
			for key, value := range wire {
				raw[key] = value
			}
			break
		}
	}
	return raw, nil
}

// modelEvalResultsAPI retrieves the Hub's submission-aware evaluation wire data.
func (c *HFCLIClient) modelEvalResultsAPI(ctx context.Context, modelID string) (map[string]any, error) {
	parts := strings.Split(modelID, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return nil, fmt.Errorf("invalid model ID %q", modelID)
	}
	query := url.Values{}
	for _, expansion := range []string{"evalResults", "sha", "baseModels"} {
		query.Add("expand[]", expansion)
	}
	path := "/api/models/" + url.PathEscape(parts[0]) + "/" + url.PathEscape(parts[1]) + "?" + query.Encode()
	var raw map[string]any
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		err = c.getHubJSON(ctx, path, &raw)
		if err == nil {
			break
		}
		if !strings.Contains(err.Error(), "429") && !strings.Contains(err.Error(), "500") && !strings.Contains(err.Error(), "502") && !strings.Contains(err.Error(), "503") && !strings.Contains(err.Error(), "504") {
			return nil, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Duration(attempt+1) * time.Second):
		}
	}
	if err != nil {
		return nil, err
	}
	id, ok := raw["id"].(string)
	if raw == nil || !ok || !strings.EqualFold(id, modelID) {
		return nil, fmt.Errorf("Hub API returned an unexpected repository identity for %s", modelID)
	}
	if _, ok := raw["evalResults"]; !ok {
		raw["_eval_results_state"] = "omitted"
		return raw, nil
	}
	if raw["evalResults"] == nil {
		raw["_eval_results_state"] = "null"
		return raw, nil
	}
	if _, ok := raw["evalResults"].([]any); !ok {
		return nil, fmt.Errorf("Hub API returned unsupported evalResults type for %s", modelID)
	}
	return raw, nil
}

// EvaluationMetadata retrieves model-card metadata and all structured
// .eval_results YAML/YML files through the hf CLI. It is used when the model
// info expansion does not expose published evaluations.
func (c *HFCLIClient) EvaluationMetadata(ctx context.Context, modelID string, revision ...string) (map[string]any, error) {
	rev := ""
	if len(revision) > 0 {
		rev = strings.TrimSpace(revision[0])
	}
	return c.downloadModelInfo(ctx, modelID, rev)
}

func (c *HFCLIClient) downloadModelInfo(ctx context.Context, modelID, revision string) (map[string]any, error) {
	directory, err := os.MkdirTemp("", "induction-hf-evals-")
	if err != nil {
		return nil, fmt.Errorf("create HF metadata temp directory: %w", err)
	}
	defer os.RemoveAll(directory)
	args := []string{"download", modelID, "--include", ".eval_results/*", "README.md"}
	if revision != "" {
		args = append(args, "--revision", revision)
	}
	args = append(args, "--local-dir", directory, "--quiet")
	cmd := exec.CommandContext(ctx, c.Path, args...)
	cmd.Env = c.commandEnv()
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("hf download of structured evaluation metadata failed: %s", sanitizeDiagnostic(stderr.String()))
	}
	cardData, err := readModelCardData(filepath.Join(directory, "README.md"))
	if err != nil {
		return nil, err
	}
	results := []any{}
	evalDirectory := filepath.Join(directory, ".eval_results")
	err = filepath.WalkDir(evalDirectory, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			if errors.Is(walkErr, os.ErrNotExist) && path == evalDirectory {
				return nil
			}
			return walkErr
		}
		if entry.IsDir() || (filepath.Ext(path) != ".yaml" && filepath.Ext(path) != ".yml") {
			return nil
		}
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		defer file.Close()
		decoder := yaml.NewDecoder(file)
		for {
			var document any
			err := decoder.Decode(&document)
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				return fmt.Errorf("decode structured eval file %q: %w", filepath.Base(path), err)
			}
			switch value := document.(type) {
			case []any:
				results = append(results, value...)
			case map[string]any:
				results = append(results, value)
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read structured evaluation metadata: %w", err)
	}
	return map[string]any{"card_data": cardData, "eval_results": results}, nil
}

func readModelCardData(path string) (map[string]any, error) {
	contents, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]any{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read model card metadata: %w", err)
	}
	lines := strings.Split(string(contents), "\n")
	if len(lines) < 3 || strings.TrimSpace(strings.TrimSuffix(lines[0], "\r")) != "---" {
		return map[string]any{}, nil
	}
	end := -1
	for i := 1; i < len(lines); i++ {
		line := strings.TrimSpace(strings.TrimSuffix(lines[i], "\r"))
		if line == "---" || line == "..." {
			end = i
			break
		}
	}
	if end < 0 {
		return nil, errors.New("model card metadata has an unterminated YAML front matter block")
	}
	var cardData map[string]any
	if err := yaml.Unmarshal([]byte(strings.Join(lines[1:end], "\n")), &cardData); err != nil {
		return nil, fmt.Errorf("decode model card YAML metadata: %w", err)
	}
	if cardData == nil {
		return map[string]any{}, nil
	}
	return cardData, nil
}

// Search returns repositories matching query, optionally scoped to provider.
func (c *HFCLIClient) Search(ctx context.Context, query string, limit int, provider string) ([]SearchResult, error) {
	args := []string{"models", "ls", "--search", query, "--limit", fmt.Sprint(limit), "--format", "json"}
	if provider != "" {
		args = append(args, "--author", provider)
	}
	cmd := exec.CommandContext(ctx, c.Path, args...)
	cmd.Env = c.commandEnv()
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if unsupportedModelsCommand(stderr.String()) {
			return c.searchAPI(ctx, query, limit, provider)
		}
		return nil, fmt.Errorf("hf models search failed: %s", sanitizeDiagnostic(stderr.String()))
	}
	var raw []hubModel
	if err := json.Unmarshal(stdout.Bytes(), &raw); err != nil {
		return nil, fmt.Errorf("decode hf model search JSON: %w", err)
	}
	results := make([]SearchResult, 0, len(raw))
	for _, item := range raw {
		id := item.ID
		if id == "" {
			id = item.ModelID
		}
		if id == "" {
			return nil, errors.New("decode hf model search JSON: result is missing id")
		}
		author := item.Author
		if author == "" {
			author, _, _ = strings.Cut(id, "/")
		}
		gated := false
		switch value := item.Gated.(type) {
		case bool:
			gated = value
		case string:
			gated = value != "" && value != "false"
		}
		results = append(results, SearchResult{SchemaVersion: 1, ID: id, Revision: item.SHA, Provider: author, Downloads: item.Downloads, Likes: item.Likes, LastModified: item.LastModified, Gated: gated, Private: item.Private})
	}
	return results, nil
}

// unsupportedModelsCommand performs the internal operation described by its signature.
func unsupportedModelsCommand(stderr string) bool {
	lower := strings.ToLower(stderr)
	return strings.Contains(lower, "invalid choice: 'models'") || strings.Contains(lower, "no such command 'models'") || strings.Contains(lower, "invalid choice: 'info'")
}

// searchAPI performs the internal operation described by its signature.
func (c *HFCLIClient) searchAPI(ctx context.Context, query string, limit int, provider string) ([]SearchResult, error) {
	values := url.Values{"search": {query}, "limit": {fmt.Sprint(limit)}, "full": {"true"}}
	if provider != "" {
		values.Set("author", provider)
	}
	var raw []hubModel
	if err := c.getHubJSON(ctx, "/api/models?"+values.Encode(), &raw); err != nil {

		return nil, fmt.Errorf("Hugging Face model search fallback failed: %w", err)
	}
	return decodeSearchResults(raw)
}

// listFilesAPI performs the internal operation described by its signature.
func (c *HFCLIClient) listFilesAPI(ctx context.Context, modelID string) (string, []ModelFile, error) {
	parts := strings.Split(modelID, "/")
	if len(parts) != 2 {
		return "", nil, fmt.Errorf("invalid model ID %q", modelID)
	}
	var raw hubModel
	if err := c.getHubJSON(ctx, "/api/models/"+url.PathEscape(parts[0])+"/"+url.PathEscape(parts[1])+"?blobs=true", &raw); err != nil {

		return "", nil, fmt.Errorf("Hugging Face model info fallback failed: %w", err)
	}
	if raw.SHA == "" {

		return "", nil, errors.New("Hugging Face model info fallback returned no immutable revision")
	}
	return raw.SHA, decodeModelFiles(raw.Siblings), nil
}

// getHubJSON performs the internal operation described by its signature.
func (c *HFCLIClient) getHubJSON(ctx context.Context, path string, target any) error {
	client := c.HTTPClient
	if client == nil {
		client = http.DefaultClient
	}
	base := strings.TrimRight(c.APIBaseURL, "/")
	if base == "" {
		base = "https://huggingface.co"
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path, http.NoBody)
	if err != nil {
		return err
	}
	if token := c.authToken(); token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))

		return fmt.Errorf("Hub API returned %s", response.Status)
	}
	const maxHubJSON = 32 << 20
	decoder := json.NewDecoder(io.LimitReader(response.Body, maxHubJSON+1))
	if err = decoder.Decode(target); err != nil {
		return fmt.Errorf("decode Hub API JSON: %w", err)
	}
	if decoder.InputOffset() > maxHubJSON {
		return fmt.Errorf("Hub API JSON exceeds %d bytes", maxHubJSON)
	}
	return nil
}

// decodeModelFiles performs the internal operation described by its signature.
func decodeModelFiles(entries []struct {
	RFilename string `json:"rfilename"`
	Path      string `json:"path"`
	Size      int64  `json:"size"`
	ETag      string `json:"etag"`
	LFS       *struct {
		OID  string `json:"oid"`
		Size int64  `json:"size"`
	} `json:"lfs"`
}) []ModelFile {
	files := make([]ModelFile, 0, len(entries))
	for _, entry := range entries {
		path := entry.RFilename
		if path == "" {
			path = entry.Path
		}
		if path == "" {
			continue
		}
		size := entry.Size
		oid := ""
		if entry.LFS != nil {
			oid = entry.LFS.OID
			if size == 0 {
				size = entry.LFS.Size
			}
		}
		files = append(files, ModelFile{Path: path, Size: size, ETag: entry.ETag, LFSOID: oid, Quantization: DetectQuantization(path)})
	}
	return files
}

// decodeSearchResults performs the internal operation described by its signature.
func decodeSearchResults(raw []hubModel) ([]SearchResult, error) {
	results := make([]SearchResult, 0, len(raw))
	for _, item := range raw {
		id := item.ID
		if id == "" {
			id = item.ModelID
		}
		if id == "" {
			return nil, errors.New("decode hf model search JSON: result is missing id")
		}
		author := item.Author
		if author == "" {
			author, _, _ = strings.Cut(id, "/")
		}
		gated := false
		switch value := item.Gated.(type) {
		case bool:
			gated = value
		case string:
			gated = value != "" && value != "false"
		}
		results = append(results, SearchResult{SchemaVersion: 1, ID: id, Revision: item.SHA, Provider: author, Downloads: item.Downloads, Likes: item.Likes, LastModified: item.LastModified, Gated: gated, Private: item.Private})
	}
	return results, nil
}

// sanitizeDiagnostic performs the internal operation described by its signature.
func sanitizeDiagnostic(value string) string {
	value = strings.TrimSpace(value)
	for _, marker := range []string{"HF_TOKEN=", "token=", "Bearer "} {
		if at := strings.Index(strings.ToLower(value), strings.ToLower(marker)); at >= 0 {
			end := strings.IndexAny(value[at+len(marker):], " \t\r\n&")
			if end < 0 {
				end = len(value) - at - len(marker)
			}
			value = value[:at+len(marker)] + "[REDACTED]" + value[at+len(marker)+end:]
		}
	}
	if len(value) > 500 {
		value = value[:500] + "…"
	}
	if value == "" {
		return "no diagnostic output"
	}
	return value
}
