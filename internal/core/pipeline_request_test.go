package induction

import "testing"

func TestDisablePipelineToolsForStructuredOutput(t *testing.T) {
	request := &ChatRequest{
		Tools:      []Tool{{Type: "function", Function: ToolFunction{Name: "get_available_memory"}}},
		ToolChoice: "auto",
	}

	disablePipelineToolsForStructuredOutput(request)

	if len(request.Tools) != 0 {
		t.Fatalf("structured-output request retained tools: %#v", request.Tools)
	}
	if request.ToolChoice != nil {
		t.Fatalf("structured-output request retained tool choice: %#v", request.ToolChoice)
	}
}
