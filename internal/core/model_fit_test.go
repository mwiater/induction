package induction

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestBuildModelFitRanksSuccessfulModelsByShape(t *testing.T) {
	root := t.TempDir()
	sessions := filepath.Join(root, "sessions")
	if err := os.MkdirAll(sessions, 0o755); err != nil {
		t.Fatal(err)
	}
	writeModelFitSession(t, sessions, "00000000-0000-0000-0000-000000000001.json", "00000000-0000-0000-0000-000000000001", "vision-model", "vision", "text", "completed", 10)
	writeModelFitSession(t, sessions, "00000000-0000-0000-0000-000000000002.json", "00000000-0000-0000-0000-000000000002", "vision-model", "vision", "text", "completed", 10)
	writeModelFitSession(t, sessions, "00000000-0000-0000-0000-000000000003.json", "00000000-0000-0000-0000-000000000003", "fast-model", "vision", "text", "completed", 20)
	writeModelFitSession(t, sessions, "00000000-0000-0000-0000-000000000004.json", "00000000-0000-0000-0000-000000000004", "other-model", "vision", "text", "error", 0)

	output := filepath.Join(root, "models", "modelsFit.json")
	fit, err := BuildModelFit(ModelFitOptions{SessionsDirectory: sessions, OutputPath: output})
	if err != nil {
		t.Fatal(err)
	}
	if len(fit.Shapes) != 1 || len(fit.Shapes[0].Models) != 3 {
		t.Fatalf("unexpected shapes: %#v", fit.Shapes)
	}
	if fit.Shapes[0].Models[0].Model != "fast-model" || fit.Shapes[0].Models[0].MedianGeneratedTPS != 20 {
		t.Fatalf("unexpected ranking: %#v", fit.Shapes[0].Models)
	}
	if fit.Statistics.SuccessfulSnapshots != 3 || fit.Statistics.FailedSnapshots != 1 {
		t.Fatalf("unexpected statistics: %#v", fit.Statistics)
	}
	if _, err := os.Stat(output); err != nil {
		t.Fatalf("output was not written: %v", err)
	}
}

func TestBuildModelFitAddsDerivedMetricsAndEvidence(t *testing.T) {
	root := t.TempDir()
	sessions := filepath.Join(root, "sessions")
	if err := os.MkdirAll(sessions, 0o755); err != nil {
		t.Fatal(err)
	}
	writeModelFitSession(t, sessions, "00000000-0000-0000-0000-000000000005.json", "00000000-0000-0000-0000-000000000005", "json-model", "text", "json", "completed", 30)
	output := filepath.Join(root, "fit.json")
	fit, err := BuildModelFit(ModelFitOptions{SessionsDirectory: sessions, OutputPath: output, Objective: "latency", MinObservations: 2})
	if err != nil {
		t.Fatal(err)
	}
	candidate := fit.Shapes[0].Models[0]
	if candidate.MedianGeneratedTPS != 30 || candidate.P90DurationMS != 10 {
		t.Fatalf("derived metrics missing: %#v", candidate)
	}
	if candidate.Recommended {
		t.Fatalf("single observation should not be recommended: %#v", candidate)
	}
	if candidate.Score <= 0 {
		t.Fatalf("expected positive score: %#v", candidate)
	}
}

func TestModelFitShapeUsesActualToolUseAndRetainsAvailability(t *testing.T) {
	snapshot := &ModelSnapshot{
		InputType:                 "vision",
		OutputType:                "text",
		ApplicationToolsAvailable: true,
		ApplicationToolsUsed:      false,
		MCPToolsAvailable:         true,
		MCPToolsUsed:              true,
	}
	shape := modelFitShapeFor(snapshot)
	if shape.ToolMode != "mcp" || shape.ToolAvailability != "mixed" {
		t.Fatalf("unexpected tool shape: %#v", shape)
	}
	if got := modelFitShapeKey(shape); got != "vision|text|generation|mcp|mixed|0|" {
		t.Fatalf("unexpected canonical shape key: %q", got)
	}
}

func writeModelFitSession(t *testing.T, directory, name, id, model, input, output, status string, tps float64) {
	t.Helper()
	session := ChatSession{Version: 1, ID: id, Type: sessionTypeDirect, Saved: true, Title: "test", Model: model, Snapshots: []*ModelSnapshot{{ModelID: model, InputType: input, OutputType: output, Outcome: &SnapshotOutcomeTelemetry{Status: status}, Workload: &SnapshotWorkloadTelemetry{PromptBytes: 100}, Timing: &SnapshotTimingTelemetry{DurationMS: 10}, Metrics: &MetricsData{Entries: map[string]interface{}{"llamacpp:predicted_tokens_seconds": tps}}}}}
	data, err := json.Marshal(session)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, name), data, 0o644); err != nil {
		t.Fatal(err)
	}
}
