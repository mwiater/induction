package playground

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	induction "github.com/mwiater/induction"
	"io"
	"net"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

//go:embed web/engine.js
var engineJS string

//go:embed web/induction.js
var sdkJS string

//go:embed web/playground.js
var playgroundJS string

const playgroundLogPath = "induction-playground.log"

type ServerOptions struct {
	Config                     *Config
	Endpoint                   string
	Token                      string
	HTTPClient                 *http.Client
	Models                     []ModelAssignment
	Inference                  PlaygroundInference
	PercentCommunicationChance float64
	MaxModels                  int
}
type Server struct {
	cfg                        *Config
	endpoint, token            string
	client                     *induction.Client
	clients                    map[string]*induction.Client
	mux                        *http.ServeMux
	mu                         sync.Mutex
	logMu                      sync.Mutex
	active                     map[string]context.CancelFunc
	assignments                map[string]ModelAssignment
	settings                   PlaygroundInference
	percentCommunicationChance float64
	maxModels                  int
	loadedModels               map[string]bool
}
type modelInfo struct {
	ID              string `json:"id"`
	UIName          string `json:"uiName,omitempty"`
	Vision          *bool  `json:"vision"`
	SystemOne       *bool  `json:"systemOne"`
	SystemOneVision *bool  `json:"systemOneVision"`
}
type inferRequest struct {
	RequestID    string   `json:"requestId"`
	SessionID    string   `json:"sessionId"`
	AgentID      string   `json:"agentId"`
	Role         string   `json:"role"`
	Model        string   `json:"model"`
	SystemPrompt string   `json:"systemPrompt"`
	UserPrompt   string   `json:"userPrompt"`
	Images       []string `json:"images"`
	Options      []struct {
		ID          string `json:"id"`
		Description string `json:"description"`
	} `json:"options"`
	MaxTokens   int     `json:"maxTokens"`
	Temperature float64 `json:"temperature"`
	TimeoutMs   int     `json:"timeoutMs"`
}
type apiError struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	RequestID string `json:"requestId,omitempty"`
}

func NewServer(o ServerOptions) (*Server, error) {
	if o.Config == nil {
		return nil, fmt.Errorf("playground config is required")
	}
	if o.Endpoint == "" {
		o.Endpoint = "http://0.0.0.0:8080"
	}
	if o.Token == "" {
		b := make([]byte, 16)
		_, _ = rand.Read(b)
		o.Token = hex.EncodeToString(b)
	}
	logFile, err := os.OpenFile(playgroundLogPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, fmt.Errorf("truncate playground log %q: %w", playgroundLogPath, err)
	}
	if err := logFile.Close(); err != nil {
		return nil, fmt.Errorf("close playground log %q: %w", playgroundLogPath, err)
	}
	assignments := make(map[string]ModelAssignment, len(o.Models))
	for _, model := range o.Models {
		assignments[model.AgentID] = model
	}
	maxModels := o.MaxModels
	if maxModels == 0 {
		maxModels = 1
	}
	clientOptions := []induction.ClientOption{induction.WithHTTPClient(o.HTTPClient)}
	clientOptions = append(clientOptions, induction.WithMaxModels(maxModels))
	if maxModels > 1 {
		clientOptions = append(clientOptions, induction.WithKeepModelsLoaded())
	}
	primary := induction.NewClient(context.Background(), o.Endpoint, clientOptions...)
	clients := map[string]*induction.Client{o.Endpoint: primary}
	for _, model := range o.Models {
		for _, endpoint := range []string{model.DecisionEndpoint, model.CommunicationEndpoint} {
			endpoint = strings.TrimRight(endpoint, "/")
			if endpoint != "" {
				if _, exists := clients[endpoint]; !exists {
					clients[endpoint] = induction.NewClient(context.Background(), endpoint, clientOptions...)
				}
			}
		}
	}
	s := &Server{cfg: o.Config, endpoint: o.Endpoint, token: o.Token, client: primary, clients: clients, active: map[string]context.CancelFunc{}, assignments: assignments, settings: o.Inference, percentCommunicationChance: o.PercentCommunicationChance, maxModels: maxModels, loadedModels: map[string]bool{}, mux: http.NewServeMux()}
	s.routes()
	return s, nil
}
func (s *Server) Token() string         { return s.token }
func (s *Server) Handler() http.Handler { return s.mux }
func (s *Server) routes() {
	s.mux.HandleFunc("/", s.index)
	s.mux.HandleFunc("/engine.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		http.ServeContent(w, r, "engine.js", time.Time{}, strings.NewReader(engineJS))
	})
	s.mux.HandleFunc("/induction.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		http.ServeContent(w, r, "induction.js", time.Time{}, strings.NewReader(sdkJS))
	})
	s.mux.HandleFunc("/playground.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		http.ServeContent(w, r, "playground.js", time.Time{}, strings.NewReader(playgroundJS))
	})
	s.mux.HandleFunc("/api/v1/health", s.health)
	s.mux.HandleFunc("/api/v1/models", s.models)
	s.mux.HandleFunc("/api/v1/playground/bootstrap", s.bootstrap)
	s.mux.HandleFunc("/api/v1/playground/runtime", s.runtime)
	s.mux.HandleFunc("/api/v1/playground/log", s.playgroundLog)
	s.mux.HandleFunc("/api/v1/inference", s.inference)
	s.mux.HandleFunc("/api/v1/decision", s.decision)
	s.mux.HandleFunc("/api/v1/inference/cancel", s.cancel)
}
func (s *Server) auth(w http.ResponseWriter, r *http.Request) bool {
	if r.Method == http.MethodPost && r.Header.Get("X-Induction-Playground-Token") != s.token {
		writeError(w, 403, "forbidden", "invalid playground token", "")
		return false
	}
	return true
}
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func writeError(w http.ResponseWriter, status int, code, msg, id string) {
	writeJSON(w, status, map[string]any{"error": apiError{Code: code, Message: msg, RequestID: id}})
}
func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"status": "ok", "apiVersion": 1})
}
func (s *Server) models(w http.ResponseWriter, r *http.Request) {
	ctx, c := context.WithTimeout(r.Context(), 5*time.Second)
	defer c()
	rows, err := s.client.ListModelCatalog(ctx)
	if err != nil {
		writeError(w, 502, "model-discovery", err.Error(), "")
		return
	}
	out := make([]modelInfo, 0, len(rows))
	for _, m := range rows {
		v := false
		for _, x := range m.InputModes {
			if x == "image" {
				v = true
			}
		}
		d := false
		for _, x := range m.OutputModes {
			if x == "decision" || x == "systemone" {
				d = true
			}
		}
		uiName := ""
		for _, assignment := range s.assignments {
			if assignment.DecisionModel == m.ID {
				uiName = assignment.DecisionUIName
			}
			if assignment.CommunicationModel == m.ID && uiName == "" {
				uiName = assignment.CommunicationUIName
			}
		}
		out = append(out, modelInfo{ID: m.ID, UIName: uiName, Vision: &v, SystemOne: &d, SystemOneVision: &v})
	}
	writeJSON(w, 200, map[string]any{"models": out})
}
func (s *Server) bootstrap(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"challengeId": s.cfg.DefaultChallenge, "challenges": s.cfg.Challenges, "models": []modelInfo{}, "assignments": s.assignments, "percentCommunicationChance": s.percentCommunicationChance, "maxModels": s.maxModels, "runToken": s.token})
}
func (s *Server) runtime(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	seen := map[string]bool{}
	loadingSeen := map[string]bool{}
	for _, client := range s.clients {
		// LoadedModelNames intentionally reads /v1/models. The OpenAI-compatible
		// endpoint is authoritative for this playground and reports states such as
		// {"status":{"value":"loaded"}} for every resident model.
		names, err := client.LoadedModelNames(ctx)
		if err != nil {
			writeError(w, http.StatusBadGateway, "runtime-state", err.Error(), "")
			return
		}
		for _, name := range names {
			seen[name] = true
		}
	}
	loaded := make([]string, 0, len(seen))
	for name := range seen {
		loaded = append(loaded, name)
	}
	sort.Strings(loaded)
	loading := make([]string, 0, len(loadingSeen))
	for name := range loadingSeen {
		if !seen[name] {
			loading = append(loading, name)
		}
	}
	sort.Strings(loading)
	type loadedModel struct {
		Model string   `json:"model"`
		Roles []string `json:"roles"`
	}
	entries := make([]loadedModel, 0, len(loaded))
	for _, model := range loaded {
		roles := map[string]bool{}
		for _, assignment := range s.assignments {
			if assignment.DecisionModel == model {
				roles["decision"] = true
			}
			if assignment.CommunicationModel == model {
				roles["communication"] = true
			}
		}
		roleList := make([]string, 0, len(roles))
		for role := range roles {
			roleList = append(roleList, role)
		}
		sort.Strings(roleList)
		entries = append(entries, loadedModel{Model: model, Roles: roleList})
	}
	writeJSON(w, http.StatusOK, map[string]any{"loadedModels": entries, "loadingModels": loading, "maxModels": s.maxModels})
}
func (s *Server) playgroundLog(w http.ResponseWriter, r *http.Request) {
	if !s.auth(w, r) {
		return
	}
	var q struct {
		Line string `json:"line"`
	}
	if err := decode(r, &q); err != nil {
		writeError(w, http.StatusBadRequest, "malformed", err.Error(), "")
		return
	}
	line := strings.TrimRight(q.Line, "\r\n")
	if line == "" || len(line) > 64<<10 {
		writeError(w, http.StatusBadRequest, "invalid-log-line", "log line must be between 1 byte and 64 KiB", "")
		return
	}
	s.logMu.Lock()
	defer s.logMu.Unlock()
	f, err := os.OpenFile(playgroundLogPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "log-open", err.Error(), "")
		return
	}
	defer f.Close()
	if _, err := f.WriteString(line + "\n"); err != nil {
		writeError(w, http.StatusInternalServerError, "log-write", err.Error(), "")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
func (s *Server) begin(id string) (context.Context, context.CancelFunc, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.active) > 0 {
		return nil, nil, false
	}
	ctx, c := context.WithCancel(context.Background())
	s.active[id] = c
	return ctx, c, true
}
func (s *Server) end(id string) { s.mu.Lock(); delete(s.active, id); s.mu.Unlock() }
func decode(r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(nil, r.Body, 12<<20)
	return json.NewDecoder(r.Body).Decode(v)
}
func makeReq(q inferRequest) induction.ChatRequest {
	parts := []induction.ContentPart{{Type: "text", Text: q.UserPrompt}}
	for _, im := range q.Images {
		parts = append(parts, induction.ContentPart{Type: "image_url", ImageURL: &induction.ImageURLPart{URL: im, Detail: "low"}})
	}
	return induction.ChatRequest{Model: q.Model, Messages: []induction.Message{{Role: "system", Content: q.SystemPrompt}, {Role: "user", Content: parts}}, MaxTokens: &q.MaxTokens, Temperature: &q.Temperature, ChatTemplateKwargs: map[string]any{"enable_thinking": false}}
}
func (s *Server) resolveModel(agentID, role, requested string) (string, error) {
	assignment, ok := s.assignments[agentID]
	if !ok {
		return "", fmt.Errorf("unknown playground agent %q", agentID)
	}
	model := assignment.DecisionModel
	if role == "communication" {
		model = assignment.CommunicationModel
	}
	if model == "auto" {
		model = requested
	}
	if model == "" || model == "auto" {
		return "", fmt.Errorf("no %s model configured for agent %q", role, agentID)
	}
	if requested != "" && requested != "auto" && requested != model {
		return "", fmt.Errorf("model %q is not assigned to agent %q %s role", requested, agentID, role)
	}
	return model, nil
}
func (s *Server) clientFor(agentID, role string) *induction.Client {
	assignment := s.assignments[agentID]
	endpoint := assignment.DecisionEndpoint
	if role == "communication" {
		endpoint = assignment.CommunicationEndpoint
	}
	endpoint = strings.TrimRight(endpoint, "/")
	if endpoint == "" {
		return s.client
	}
	if client := s.clients[endpoint]; client != nil {
		return client
	}
	return s.client
}
func switchModel(ctx context.Context, client *induction.Client, model string, maxModels int) (*induction.SwitchResult, error) {
	var result *induction.SwitchResult
	var err error
	if maxModels <= 1 {
		result, err = client.SwitchModel(ctx, model, induction.WithUnloadOthers(true))
	} else {
		result, err = client.SwitchModel(ctx, model, induction.WithUnloadOthers(false))
	}
	if err != nil {
		return nil, err
	}
	if maxModels > 1 && result != nil && len(result.Unloaded) > 0 {
		return result, fmt.Errorf("backend unloaded %d model(s) while maxModels=%d; expected all loaded models to remain resident", len(result.Unloaded), maxModels)
	}
	return result, nil
}
func (s *Server) recordSwitch(result *induction.SwitchResult) {
	if result == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, unloaded := range result.Unloaded {
		delete(s.loadedModels, unloaded.Model)
	}
	s.loadedModels[result.Target] = true
}
func (s *Server) inference(w http.ResponseWriter, r *http.Request) {
	if !s.auth(w, r) {
		return
	}
	var q inferRequest
	if err := decode(r, &q); err != nil {
		writeError(w, 400, "malformed", err.Error(), q.RequestID)
		return
	}
	requestStarted := time.Now()
	model, err := s.resolveModel(q.AgentID, q.Role, q.Model)
	if err != nil {
		writeError(w, 400, "invalid-model-assignment", err.Error(), q.RequestID)
		return
	}
	ctx, stop, ok := s.begin(q.RequestID)
	if !ok {
		writeError(w, 409, "busy", "another inference is active", q.RequestID)
		return
	}
	defer s.end(q.RequestID)
	defer stop()
	if q.TimeoutMs < 1000 {
		q.TimeoutMs = s.settings.TimeoutMs
		if q.TimeoutMs < 1000 {
			q.TimeoutMs = 180000
		}
	}
	if q.MaxTokens <= 0 {
		q.MaxTokens = s.settings.CommunicationMaxTokens
	}
	if q.Temperature == 0 {
		q.Temperature = s.settings.CommunicationTemperature
	}
	ctx, stop = context.WithTimeout(ctx, time.Duration(q.TimeoutMs)*time.Millisecond)
	defer stop()
	q.Model = model
	client := s.clientFor(q.AgentID, "communication")
	switchResult, err := switchModel(ctx, client, model, s.maxModels)
	if err != nil {
		writeError(w, 502, "model-switch", err.Error(), q.RequestID)
		return
	}
	s.recordSwitch(switchResult)
	loadDuration := time.Duration(0)
	if switchResult != nil {
		loadDuration = switchResult.Duration
	}
	req := makeReq(q)
	inferenceStarted := time.Now()
	snap, err := client.GenerateSnapshot(ctx, &req)
	if err != nil {
		writeError(w, 502, "upstream", err.Error(), q.RequestID)
		return
	}
	content := ""
	if len(snap.Interaction) > 0 {
		content = snap.Interaction[len(snap.Interaction)-1].Content
	}
	writeJSON(w, 200, map[string]any{"requestId": q.RequestID, "sessionId": q.SessionID, "model": q.Model, "content": content, "parsed": nil, "metrics": snap.Metrics, "sessionRef": nil, "timing": map[string]int64{"modelLoadMs": loadDuration.Milliseconds(), "inferenceMs": time.Since(inferenceStarted).Milliseconds(), "totalMs": time.Since(requestStarted).Milliseconds()}})
}
func (s *Server) decision(w http.ResponseWriter, r *http.Request) {
	if !s.auth(w, r) {
		return
	}
	var q inferRequest
	if err := decode(r, &q); err != nil {
		writeError(w, 400, "malformed", err.Error(), q.RequestID)
		return
	}
	requestStarted := time.Now()
	model, err := s.resolveModel(q.AgentID, "decision", q.Model)
	if err != nil {
		writeError(w, 400, "invalid-model-assignment", err.Error(), q.RequestID)
		return
	}
	if len(q.Options) < 2 {
		writeError(w, 400, "invalid-options", "at least two options are required", q.RequestID)
		return
	}
	ctx, stop, ok := s.begin(q.RequestID)
	if !ok {
		writeError(w, 409, "busy", "another inference is active", q.RequestID)
		return
	}
	defer s.end(q.RequestID)
	defer stop()
	cand := map[string]string{}
	for _, o := range q.Options {
		cand[o.ID] = o.Description
	}
	q.Model = model
	client := s.clientFor(q.AgentID, "decision")
	switchResult, err := switchModel(ctx, client, model, s.maxModels)
	if err != nil {
		writeError(w, 502, "model-switch", err.Error(), q.RequestID)
		return
	}
	s.recordSwitch(switchResult)
	loadDuration := time.Duration(0)
	if switchResult != nil {
		loadDuration = switchResult.Duration
	}
	req := makeReq(q)
	req.Decision = &induction.DecisionConfig{Endpoint: "systemone", Candidates: cand, Instructions: q.UserPrompt, QuestionID: "playground"}
	inferenceStarted := time.Now()
	snap, err := client.GenerateSnapshot(ctx, &req)
	if err != nil {
		writeError(w, 502, "upstream", err.Error(), q.RequestID)
		return
	}
	var d induction.DecisionResult
	modelOutput := ""
	if len(snap.Interaction) > 0 {
		modelOutput = snap.Interaction[len(snap.Interaction)-1].Response
		if err := json.Unmarshal([]byte(snap.Interaction[len(snap.Interaction)-1].Content), &d); err != nil {
			writeError(w, 422, "invalid-model-output", err.Error(), q.RequestID)
			return
		}
	}
	writeJSON(w, 200, map[string]any{"requestId": q.RequestID, "sessionId": q.SessionID, "model": q.Model, "selectedOptionId": d.SelectedCandidate, "modelOutput": modelOutput, "metrics": snap.Metrics, "sessionRef": nil, "timing": map[string]int64{"modelLoadMs": loadDuration.Milliseconds(), "inferenceMs": time.Since(inferenceStarted).Milliseconds(), "totalMs": time.Since(requestStarted).Milliseconds()}})
}
func (s *Server) cancel(w http.ResponseWriter, r *http.Request) {
	if !s.auth(w, r) {
		return
	}
	var q struct {
		RequestID string `json:"requestId"`
	}
	if err := decode(r, &q); err != nil {
		writeError(w, 400, "malformed", err.Error(), q.RequestID)
		return
	}
	s.mu.Lock()
	if c := s.active[q.RequestID]; c != nil {
		c()
	}
	s.mu.Unlock()
	writeJSON(w, 200, map[string]any{"requestId": q.RequestID, "cancelled": true})
}
func (s *Server) index(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; img-src 'self' data:")
	_, _ = io.WriteString(w, htmlPage)
}
func (s *Server) ListenAndServe(ctx context.Context, host string, port int) error {
	if host != "0.0.0.0" {
		return fmt.Errorf("playground must bind to 0.0.0.0")
	}
	ln, err := net.Listen("tcp", fmt.Sprintf("%s:%d", host, port))
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: s.Handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second}
	go func() { <-ctx.Done(); _ = srv.Shutdown(context.Background()) }()
	return srv.Serve(ln)
}

const htmlPage = "<!doctype html><html><head><meta charset='utf-8'><meta name='viewport' content='width=device-width'><title>Induction Playground</title><style>html,body{margin:0;width:100%;height:100%;overflow:hidden;font:16px system-ui;background:#111827;color:#e5e7eb}body{padding:12px 18px 255px;box-sizing:border-box}h1{margin:0 0 4px;font-size:32px}#status{margin:4px 0;color:#bfdbfe}main{display:grid;grid-template-columns:minmax(0,1fr) 290px;gap:20px;align-items:start;padding:6px 0 12px;height:calc(100vh - 105px);box-sizing:border-box}#challenge-card{min-width:0;min-height:0}#challenge-description{color:#cbd5e1;margin:4px 0 8px}canvas{display:block;width:auto;max-width:100%;height:auto;max-height:calc(100vh - 340px);background:#17212e;border:1px solid #475569;image-rendering:auto}#start{display:block;margin:10px auto 0;padding:8px 24px;border:0;border-radius:6px;background:#2563eb;color:white;font-size:17px;cursor:pointer}#start:disabled{background:#475569;cursor:wait}#speech-panel{position:sticky;top:12px;height:calc(100vh - 135px);min-height:150px;background:#020617;border:1px solid #334155;border-radius:6px;padding:12px;box-sizing:border-box}#speech-panel h2{font-size:17px;margin:0 0 8px}#speech-log{height:calc(100% - 30px);overflow:auto;margin:0;color:#d1d5db;font:13px ui-monospace,SFMono-Regular,Menlo,monospace;white-space:pre-wrap}#runtime-status{position:fixed;z-index:6;left:0;right:0;bottom:155px;height:60px;padding:7px 18px;box-sizing:border-box;overflow:hidden;background:#0f172a;color:#bfdbfe;border-top:1px solid #334155;border-bottom:1px solid #334155;font:13px ui-monospace,SFMono-Regular,Menlo,monospace;white-space:pre-line}#event-log{position:fixed;z-index:5;left:0;right:0;bottom:0;height:155px;margin:0;padding:10px 18px;box-sizing:border-box;overflow:auto;background:#020617;color:#d1d5db;border-top:2px solid #334155;font:13px ui-monospace,SFMono-Regular,Menlo,monospace;white-space:pre-wrap}#event-log .log-entry{margin:0 0 5px;white-space:pre-wrap}@media(max-width:800px){html,body{overflow:auto}body{padding-bottom:230px}main{grid-template-columns:1fr;height:auto}canvas{max-height:calc(100vh - 380px);max-width:100%}#speech-panel{position:relative;top:auto;height:170px}#runtime-status{bottom:130px;height:60px}#event-log{height:130px}}</style></head><body><h1>Induction Playground</h1><div id='status' aria-live='polite'>Connecting...</div><main><section id='challenge-card'><h2 id='challenge-name'></h2><p id='challenge-description'></p><canvas id='world'></canvas><button id='start' type='button'>Start challenge</button></section><aside id='speech-panel'><h2>Conversation</h2><pre id='speech-log' aria-live='polite'>No messages yet.</pre></aside></main><div id='runtime-status' role='status' aria-live='polite'>Loaded: - (Status: idle | Role: -)</div><div id='event-log' role='log' aria-label='Playground event log'>Waiting for bootstrap...</div><script src='/engine.js'></script><script src='/induction.js'></script><script src='/playground.js'></script></body></html>"
