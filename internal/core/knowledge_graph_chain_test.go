package induction

import (
	"path/filepath"
	"testing"
)

func TestEmergentKnowledgeGraphChainReconstructsPipelineStages(t *testing.T) {
	original, err := LoadPipeline(filepath.Join("../../pipelines", "pipeline.emergent-knowledge-graph-01.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	profile, err := LoadPipeline(filepath.Join("../../chains", "pipelines", "pipeline.emergent-knowledge-graph-01.profile.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	graph, err := LoadPipeline(filepath.Join("../../chains", "pipelines", "pipeline.emergent-knowledge-graph-01.graph.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	chain, err := LoadChain(filepath.Join("../../chains", "chain.emergent-knowledge-graph-01.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if len(chain.Pipelines) != 2 || chain.Pipelines[0].Inherit != "none" || chain.Pipelines[1].Inherit != "final" {
		t.Fatalf("chain stages = %#v", chain.Pipelines)
	}
	if len(profile.Steps) != 1 || profile.Steps[0].Name != "profile-lens" {
		t.Fatalf("profile stage = %#v", profile.Steps)
	}
	if len(graph.Steps) != len(original.Steps) {
		t.Fatalf("graph step count = %d, original = %d", len(graph.Steps), len(original.Steps))
	}
	for i, step := range original.Steps {
		if graph.Steps[i].Name != step.Name && !(i == 0 && graph.Steps[i].Name == "restore-profile") {
			t.Fatalf("graph step %d = %q, original = %q", i, graph.Steps[i].Name, step.Name)
		}
	}
	if graph.Steps[len(graph.Steps)-1].Name != "finalize-knowledge-graph" {
		t.Fatalf("graph final step = %q", graph.Steps[len(graph.Steps)-1].Name)
	}
}
