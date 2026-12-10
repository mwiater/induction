package induction

// disablePipelineToolsForStructuredOutput removes tools inherited from an
// earlier pipeline step before sending a structured-output request. The
// inference server does not allow response_format/json_schema together with
// tools. Application-tool pipelines intentionally use separate tool and
// formatting steps, so tools are not needed on the formatting step.
func disablePipelineToolsForStructuredOutput(request *ChatRequest) {
	if request == nil {
		return
	}
	request.Tools = nil
	request.ToolChoice = nil
}
