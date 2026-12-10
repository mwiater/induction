package induction_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	induction "github.com/mwiater/induction"
)

func TestPublicAttachmentAndSourceWrappers(t *testing.T) {
	if !induction.IsRemoteSource("https://example.com/file.txt") || induction.IsRemoteSource("file.txt") || induction.IsRemoteSource("ftp://example.com/file") {
		t.Fatal("unexpected remote-source classification")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "notes.pdf")
	if err := os.WriteFile(path, []byte("%PDF-1.4\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	dataURL, filename, err := induction.FileDataURL(path, 1024)
	if err != nil || filename != "notes.pdf" || !strings.HasPrefix(dataURL, "data:application/pdf;base64,") {
		t.Fatalf("FileDataURL = %q, %q, %v", dataURL, filename, err)
	}
	if _, err := induction.ImageDataURL(path, 1024); err == nil {
		t.Fatal("text file was accepted as an image")
	}
	if _, _, err := induction.FileDataURL(path, 0); err == nil {
		t.Fatal("zero attachment limit was accepted")
	}
}

func TestPublicPipelineAndDashboardWrappers(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "pipeline.yaml")
	if err := os.WriteFile(path, []byte("name: demo\nsteps:\n  - name: answer\n    model: model-a\n    userPrompt: hello\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	pipeline, err := induction.LoadPipeline(path)
	if err != nil || pipeline.Name != "demo" {
		t.Fatalf("LoadPipeline = %#v, %v", pipeline, err)
	}
	if got, err := induction.ResolveArtifactPath("artifacts/{{ source.basename }}.json", induction.ArtifactPathContext{InputSet: induction.InputSet{Files: []string{path}}}); err != nil || got != "artifacts/pipeline.json" {
		t.Fatalf("ResolveArtifactPath = %q, %v", got, err)
	}
	metrics, err := induction.BuildDashboardMetrics(filepath.Join(dir, "sessions"))
	if err != nil || metrics == nil {
		t.Fatalf("BuildDashboardMetrics = %#v, %v", metrics, err)
	}
	metricsPath := filepath.Join(dir, "metrics.json")
	if err := induction.WriteDashboardMetrics(metricsPath, metrics); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(metricsPath); err != nil {
		t.Fatal(err)
	}
}
