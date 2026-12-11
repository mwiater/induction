package cli

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateHFRepo(t *testing.T) {
	for _, repo := range []string{"owner/model", "org/team/model"} {
		if err := validateHFRepo(repo); err != nil {
			t.Errorf("%q rejected: %v", repo, err)
		}
	}
	for _, repo := range []string{"", "model", "/owner/model", "owner/../model", "owner/model?x=1", "owner/model\n"} {
		if err := validateHFRepo(repo); err == nil {
			t.Errorf("%q unexpectedly accepted", repo)
		}
	}
}

func TestHFClientUsesTokenOnlyOnHubAndBoundsResponses(t *testing.T) {
	var auth string
	client := &http.Client{Transport: hfRoundTrip(func(r *http.Request) (*http.Response, error) {
		auth = r.Header.Get("Authorization")
		return hfResponse(`{"id":"owner/model","sha":"abc"}`), nil
	})}
	c := newHFClient("secret", client)
	c.hub = "https://hub.test"
	got, err := c.model(context.Background(), "owner/model", "main")
	if err != nil || auth != "Bearer secret" || got.SchemaVersion != 1 {
		t.Fatalf("model=%+v err=%v auth=%q", got, err, auth)
	}
	if got.Sources[0].URL != "https://hub.test/api/models/owner/model/revision/main" {
		t.Fatalf("unexpected revision URL: %s", got.Sources[0].URL)
	}
	c.http = &http.Client{Transport: hfRoundTrip(func(r *http.Request) (*http.Response, error) {
		return hfResponse(strings.Repeat("x", hfJSONLimit+1)), nil
	})}
	if _, _, err := c.json(context.Background(), "/api/models/owner/model", nil); err == nil {
		t.Fatal("expected bounded response error")
	}
}

type hfRoundTrip func(*http.Request) (*http.Response, error)

func (f hfRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func hfResponse(body string) *http.Response {
	return &http.Response{StatusCode: http.StatusOK, Status: "200 OK", Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}
}

func TestHFExportAtomicAndRejectsSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "result.json")
	if err := writeHFExport(target, map[string]string{"ok": "yes"}); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(target); err != nil || !strings.Contains(string(data), `"ok": "yes"`) {
		t.Fatalf("export=%q err=%v", data, err)
	}
	link := filepath.Join(dir, "link.json")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if err := writeHFExport(link, map[string]bool{"bad": true}); err == nil {
		t.Fatal("expected symlink rejection")
	}
}
