package modelmanager

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestModelEvalResultsAPIUsesRepeatedExpansion(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/models/Qwen/Qwen3-Coder-Next" {
			t.Errorf("path = %s", r.URL.Path)
		}
		values := r.URL.Query()["expand[]"]
		if len(values) != 3 || values[0] != "evalResults" || values[1] != "sha" || values[2] != "baseModels" {
			t.Errorf("expansions = %v", values)
		}
		_, _ = w.Write([]byte(`{"id":"Qwen/Qwen3-Coder-Next","evalResults":[{"filename":".eval_results/mmlu-pro.yaml","data":{"dataset":{"id":"TIGER-Lab/MMLU-Pro"},"value":80.52}}],"sha":"abc"}`))
	}))
	defer server.Close()
	client := &HFCLIClient{HTTPClient: server.Client(), APIBaseURL: server.URL}
	raw, err := client.modelEvalResultsAPI(context.Background(), "Qwen/Qwen3-Coder-Next")
	if err != nil {
		t.Fatal(err)
	}
	if len(raw["evalResults"].([]any)) != 1 || raw["sha"] != "abc" {
		t.Fatalf("raw = %#v", raw)
	}
}

func TestModelEvalResultsAPIMarksMissingField(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"id":"org/model"}`))
	}))
	defer server.Close()
	client := &HFCLIClient{HTTPClient: server.Client(), APIBaseURL: server.URL}
	raw, err := client.modelEvalResultsAPI(context.Background(), "org/model")
	if err != nil || raw["_eval_results_state"] != "omitted" {
		t.Fatalf("missing field state = %#v, error = %v", raw, err)
	}
}
