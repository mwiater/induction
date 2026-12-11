package cli

import (
	"os"
	"path/filepath"
	"testing"

	induction "github.com/mwiater/induction"
	"github.com/mwiater/induction/internal/pipelinegen"
)

func TestResolvePipelineSelectsCompatibleLocalModel(t *testing.T) {
	dir := t.TempDir()
	image := filepath.Join(dir, "image.jpg")
	if err := os.WriteFile(image, []byte("image"), 0o600); err != nil {
		t.Fatal(err)
	}
	template := filepath.Join(dir, "template.yaml")
	if err := os.WriteFile(template, []byte("name: demo\nsteps:\n  - name: extract\n    model: missing-model\n    userPrompt: read the image\n    image: image.jpg\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(dir, "out", "demo.yaml")
	fit := &pipelineFitFile{Shapes: []induction.ModelFitShape{{
		ShapeKey: "vision|text|generation|none|none|1|small", InputType: "vision", OutputType: "text", TaskMode: "generation", ToolMode: "none", ToolAvailability: "none", AttachmentCount: 1, PromptSize: "small",
		Models: []induction.ModelFitCandidate{{Model: "local-vision", Score: .9, SuccessfulRuns: 10, Recommended: true}},
	}}}
	catalog := []induction.ModelCatalogEntry{{ID: "local-vision", Capabilities: induction.ModelCapabilities{ImageInput: true}}}
	report, pipeline, err := resolvePipeline(template, output, fit, catalog, "balanced", true, true)
	if err != nil {
		t.Fatal(err)
	}
	if report.Steps[0].ResolvedModel != "local-vision" || pipeline.Steps[0].Model != "local-vision" {
		t.Fatalf("unexpected resolution: %#v %#v", report, pipeline.Steps)
	}
	if pipeline.Steps[0].Image != "../image.jpg" {
		t.Fatalf("unexpected output-relative image path: %q", pipeline.Steps[0].Image)
	}
	if err := pipelinegen.WritePipeline(output, pipeline, true); err != nil {
		t.Fatal(err)
	}
	written, err := induction.LoadPipeline(output)
	if err != nil {
		t.Fatal(err)
	}
	if written.Steps[0].Image != filepath.Join(dir, "image.jpg") {
		t.Fatalf("written pipeline did not resolve image relative to output: %q", written.Steps[0].Image)
	}
}
