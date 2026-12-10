package cli

// This file contains the read-only Hugging Face transport used by the
// inspection commands. It intentionally does not replace modelmanager's hf
// CLI client: downloads and existing model-management behavior remain there.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"
)

const (
	hfHubOrigin    = "https://huggingface.co"
	hfViewerOrigin = "https://datasets-server.huggingface.co"
	hfJSONLimit    = 16 << 20
	hfTextLimit    = 2 << 20
	hfPageLimit    = 20
	hfDefaultLimit = 50
	hfMaximumLimit = 500
)

type hfSource struct {
	URL       string `json:"url"`
	Repo      string `json:"repo,omitempty"`
	Revision  string `json:"revision,omitempty"`
	Path      string `json:"path,omitempty"`
	FetchedAt string `json:"fetched_at"`
	Method    string `json:"method"`
}

type hfWarning struct{ Code, Message string }

type hfEnvelope struct {
	SchemaVersion int         `json:"schema_version"`
	Data          any         `json:"data"`
	Sources       []hfSource  `json:"sources"`
	Warnings      []hfWarning `json:"warnings,omitempty"`
	Partial       bool        `json:"partial,omitempty"`
}

type hfClient struct {
	hub, viewer, token string
	http               *http.Client
	now                func() time.Time
}

func newHFClient(token string, client *http.Client) *hfClient {
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	return &hfClient{hub: hfHubOrigin, viewer: hfViewerOrigin, token: token, http: client, now: time.Now}
}

func validateHFRepo(repo string) error {
	if strings.TrimSpace(repo) == "" || strings.ContainsAny(repo, "\\\x00\r\n\t") || strings.HasPrefix(repo, "/") || strings.Contains(repo, "..") {
		return fmt.Errorf("invalid Hugging Face repository %q", repo)
	}
	parts := strings.Split(strings.Trim(repo, "/"), "/")
	if len(parts) < 2 || len(parts) > 3 {
		return fmt.Errorf("repository must be owner/name")
	}
	for _, p := range parts {
		if p == "" || p == "." || strings.ContainsAny(p, "?#") {
			return fmt.Errorf("invalid repository %q", repo)
		}
	}
	return nil
}

func (c *hfClient) get(ctx context.Context, origin, route string, query url.Values, textLimit int) ([]byte, string, error) {
	if !strings.HasPrefix(route, "/") {
		return nil, "", errors.New("invalid Hub route")
	}
	u, err := url.Parse(origin + route)
	if err != nil {
		return nil, "", err
	}
	u.RawQuery = query.Encode()
	var last error
	for attempt := 0; attempt < 3; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), http.NoBody)
		if err != nil {
			return nil, "", err
		}
		if c.token != "" && origin == c.hub {
			req.Header.Set("Authorization", "Bearer "+c.token)
		}
		resp, err := c.http.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return nil, "", ctx.Err()
			}
			last = err
		} else {
			body, readErr := io.ReadAll(io.LimitReader(resp.Body, int64(textLimit)+1))
			resp.Body.Close()
			if readErr != nil {
				return nil, "", readErr
			}
			if len(body) > textLimit {
				return nil, "", fmt.Errorf("Hugging Face response exceeds %d-byte limit", textLimit)
			}
			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				return body, u.String(), nil
			}
			last = fmt.Errorf("Hugging Face request failed: %s", hfStatus(resp.StatusCode))
			if resp.StatusCode != 429 && resp.StatusCode != 502 && resp.StatusCode != 503 && resp.StatusCode != 504 && resp.StatusCode != 500 {
				return nil, "", last
			}
			if retry := resp.Header.Get("Retry-After"); retry != "" {
				if d, e := time.ParseDuration(retry + "s"); e == nil && d < 10*time.Second {
					time.Sleep(d)
				}
			}
		}
		if attempt < 2 {
			time.Sleep(time.Duration(20+rand.Intn(40)) * time.Millisecond)
		}
	}
	return nil, "", last
}

func hfStatus(code int) string {
	switch code {
	case 401, 403:
		return "authentication or gated access"
	case 404:
		return "repository or resource not found"
	case 429:
		return "rate limited"
	}
	return fmt.Sprintf("HTTP %d", code)
}

func (c *hfClient) json(ctx context.Context, route string, q url.Values) (any, hfSource, error) {
	body, rawURL, err := c.get(ctx, c.hub, route, q, hfJSONLimit)
	if err != nil {
		return nil, hfSource{}, err
	}
	var v any
	dec := json.NewDecoder(strings.NewReader(string(body)))
	dec.UseNumber()
	if err := dec.Decode(&v); err != nil {
		return nil, hfSource{}, fmt.Errorf("malformed Hugging Face JSON: %w", err)
	}
	return v, hfSource{URL: rawURL, FetchedAt: c.now().UTC().Format(time.RFC3339), Method: "GET"}, nil
}

func hfPath(parts ...string) string {
	escaped := make([]string, len(parts))
	for i, p := range parts {
		escaped[i] = url.PathEscape(p)
	}
	return path.Join(append([]string{"/api"}, escaped...)...)
}

func hfRepoPath(repo, suffix string) string {
	parts := strings.Split(repo, "/")
	return hfPath(append([]string{"models"}, append(parts, suffix)...)...)
}

func (c *hfClient) model(ctx context.Context, repo, revision string) (hfEnvelope, error) {
	if err := validateHFRepo(repo); err != nil {
		return hfEnvelope{}, err
	}
	route := hfRepoPath(repo, "")
	if revision != "" {
		route = hfPath(append([]string{"models"}, append(strings.Split(repo, "/"), "revision", revision)...)...)
	}
	v, source, err := c.json(ctx, route, nil)
	if err != nil {
		return hfEnvelope{}, err
	}
	source.Repo, source.Revision = repo, revision
	return hfEnvelope{SchemaVersion: 1, Data: v, Sources: []hfSource{source}}, nil
}

func (c *hfClient) tree(ctx context.Context, repo, revision string, datasets bool) (hfEnvelope, error) {
	if err := validateHFRepo(repo); err != nil {
		return hfEnvelope{}, err
	}
	origin, prefix := c.hub, "models"
	if datasets {
		prefix = "datasets"
	}
	parts := strings.Split(repo, "/")
	pathParts := append([]string{prefix}, append(parts, "tree", revision)...)
	route := hfPath(pathParts...)
	v, rawURL, err := c.get(ctx, origin, route, url.Values{"recursive": {"true"}, "expand": {"false"}}, hfJSONLimit)
	if err != nil {
		return hfEnvelope{}, err
	}
	var data any
	if err := json.Unmarshal(v, &data); err != nil {
		return hfEnvelope{}, fmt.Errorf("malformed tree JSON: %w", err)
	}
	source := hfSource{URL: rawURL, Repo: repo, Revision: revision, FetchedAt: c.now().UTC().Format(time.RFC3339), Method: "GET"}
	return hfEnvelope{SchemaVersion: 1, Data: data, Sources: []hfSource{source}}, nil
}
