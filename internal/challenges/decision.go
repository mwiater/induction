package challenges

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	induction "github.com/mwiater/induction"
)

type Decider interface {
	Decide(context.Context, string, string, []Action) (Decision, error)
}
type Decision struct {
	ActionID      string
	Attempts      int
	Latency       time.Duration
	Raw           string
	UsedHelper    bool
	HelperModel   string
	HelperOutcome string
}
type ClientDecider struct {
	Client         *induction.Client
	Model          string
	Retries        int
	HelperClient   *induction.Client
	HelperModel    string
	ResponseFormat *induction.ResponseFormat
	JSONSchema     any
}

func (d ClientDecider) Decide(ctx context.Context, observation, question string, actions []Action) (Decision, error) {
	if d.Client == nil || d.Model == "" {
		return Decision{}, fmt.Errorf("decision client and model are required")
	}
	result, err := d.textDecision(ctx, observation, question, actions, false, d.Retries)
	if err == nil {
		return result, nil
	}
	if d.HelperClient == nil || d.HelperModel == "" {
		return result, err
	}
	outcome, helperErr := d.askRepairHelper(ctx, observation, question)
	result.UsedHelper = true
	result.HelperModel = d.HelperModel
	result.HelperOutcome = outcome
	if helperErr != nil {
		return result, fmt.Errorf("challenger output failed; decision helper %s: %w", outcome, helperErr)
	}
	if outcome != "retry" {
		return result, fmt.Errorf("challenger output failed; decision helper selected %s", outcome)
	}
	retry, retryErr := d.textDecision(ctx, observation, question, actions, true, 0)
	retry.Attempts += result.Attempts
	retry.UsedHelper = true
	retry.HelperModel = d.HelperModel
	retry.HelperOutcome = "retry"
	if retryErr != nil {
		return retry, retryErr
	}
	return retry, nil
}

func (d ClientDecider) textDecision(ctx context.Context, observation, question string, actions []Action, repair bool, retries int) (Decision, error) {
	var last error
	total := 0
	for attempt := 0; attempt <= max(0, retries); attempt++ {
		total++
		started := time.Now()
		prompt := observation + "\n\nRespond with exactly one action ID."
		if repair {
			prompt = "Your previous response was invalid. Do not explain or recommend an action. Output exactly one legal action ID from the supplied grammar.\n\n" + prompt
		}
		request := &induction.ChatRequest{Model: d.Model, MaxTokens: intPtr(32), Grammar: ActionGrammar(actions), Messages: []induction.Message{{Role: "system", Content: question}, {Role: "user", Content: prompt}}}
		if d.ResponseFormat != nil {
			request.Grammar = ""
			request.ResponseFormat = d.ResponseFormat
			request.JSONSchema = d.JSONSchema
		}
		if d.ResponseFormat != nil {
			request.Messages[1].Content = fmt.Sprint(request.Messages[1].Content) + "\n\nReturn one JSON object with the required action property and no other text."
		}
		response, err := d.Client.GenerateSnapshot(ctx, request)
		if err != nil && request.Grammar != "" {
			request.Grammar = ""
			response, err = d.Client.GenerateSnapshot(ctx, request)
		}
		if err != nil && d.ResponseFormat != nil {
			request.ResponseFormat = nil
			request.JSONSchema = nil
			request.Grammar = ActionGrammar(actions)
			response, err = d.Client.GenerateSnapshot(ctx, request)
		}
		if err == nil && response != nil && len(response.Interaction) > 0 {
			content := interactionText(response.Interaction[0])
			if action := matchAction(content, actions); action != "" {
				return Decision{ActionID: action, Attempts: total, Latency: time.Since(started), Raw: content}, nil
			}
			last = fmt.Errorf("text response did not contain a legal action ID: %q", content)
			if request.Grammar != "" {
				request.Grammar = ""
				fallback, fallbackErr := d.Client.GenerateSnapshot(ctx, request)
				if fallbackErr == nil && fallback != nil && len(fallback.Interaction) > 0 {
					fallbackContent := interactionText(fallback.Interaction[0])
					if action := matchAction(fallbackContent, actions); action != "" {
						return Decision{ActionID: action, Attempts: total, Latency: time.Since(started), Raw: fallbackContent}, nil
					}
					last = fmt.Errorf("text response did not contain a legal action ID: %q", fallbackContent)
				} else if fallbackErr != nil {
					last = fallbackErr
				}
			}
		} else {
			last = err
		}
	}
	if last == nil {
		last = fmt.Errorf("malformed decision response")
	}
	return Decision{Attempts: total}, last
}

func (d ClientDecider) askRepairHelper(ctx context.Context, observation, question string) (string, error) {
	candidates := map[string]string{"retry": "Retry the same challenger model with a format-only correction", "abort": "Abort this challenger trial; do not choose an action"}
	response, err := d.HelperClient.GenerateSnapshot(ctx, &induction.ChatRequest{Model: d.HelperModel, Messages: []induction.Message{{Role: "user", Content: observation}}, Decision: &induction.DecisionConfig{Endpoint: "systemone", Candidates: candidates, Instructions: question + "\nClassify only whether the challenger should receive one format-repair retry. Never choose or recommend a reactor action.", QuestionID: "protocol_repair"}})
	if err != nil {
		return "error", err
	}
	if response == nil || len(response.Interaction) == 0 {
		return "invalid", fmt.Errorf("decision helper returned no interaction")
	}
	var decoded induction.DecisionResult
	if err := json.Unmarshal([]byte(interactionText(response.Interaction[0])), &decoded); err != nil {
		return "invalid", err
	}
	switch strings.ToLower(strings.TrimSpace(decoded.SelectedValue)) {
	case "retry":
		return "retry", nil
	case "abort":
		return "abort", nil
	default:
		return "invalid", fmt.Errorf("decision helper returned invalid repair choice %q", decoded.SelectedValue)
	}
}

// interactionText accepts the normal visible response and the reasoning
// channel used by some reasoning-capable models for short constrained
// answers. A model may emit a valid action in reasoning_content while leaving
// content empty; that is still actionable for the challenge protocol.
func interactionText(interaction induction.Interaction) string {
	if content := strings.TrimSpace(interaction.Content); content != "" {
		return content
	}
	return strings.TrimSpace(interaction.ReasoningContent)
}

func intPtr(v int) *int { return &v }
func ActionGrammar(actions []Action) string {
	if len(actions) == 0 {
		return ""
	}
	parts := make([]string, 0, len(actions))
	for _, a := range actions {
		parts = append(parts, "\""+strings.NewReplacer("\\", "\\\\", "\"", "\\\"").Replace(a.ID)+"\"")
	}
	return "root ::= " + strings.Join(parts, " | ") + "\n"
}
func matchAction(content string, actions []Action) string {
	content = strings.TrimSpace(strings.Trim(content, "`\"' .,:;"))
	if strings.HasPrefix(content, "{") {
		var object struct {
			Action string `json:"action"`
		}
		if json.Unmarshal([]byte(content), &object) == nil && object.Action != "" {
			return matchAction(object.Action, actions)
		}
	}
	if ordinal, err := strconv.Atoi(content); err == nil && ordinal >= 1 && ordinal <= len(actions) {
		return actions[ordinal-1].ID
	}
	fields := strings.Fields(content)
	if len(fields) >= 2 {
		if ordinal, err := strconv.Atoi(strings.Trim(fields[0], ".:)")); err == nil && ordinal >= 1 && ordinal <= len(actions) {
			for _, a := range actions {
				if strings.EqualFold(fields[1], a.ID) {
					return a.ID
				}
			}
			return actions[ordinal-1].ID
		}
	}
	for _, a := range actions {
		if strings.EqualFold(content, a.ID) || strings.EqualFold(content, a.Label) {
			return a.ID
		}
	}
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(strings.Trim(line, "`\"' .,:;"))
		for _, a := range actions {
			if strings.EqualFold(line, a.ID) || strings.EqualFold(line, a.Label) {
				return a.ID
			}
		}
	}
	return ""
}
