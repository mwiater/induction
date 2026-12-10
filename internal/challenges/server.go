package challenges

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	induction "github.com/mwiater/induction"
)

//go:embed web/index.html
var indexHTML string

//go:embed web/app.js
var appJS string

//go:embed web/spectator.css
var spectatorCSS string

type ServerOptions struct {
	Config     *Config
	Endpoint   string
	HTTPClient *http.Client
}
type Server struct {
	cfg          *Config
	endpoint     string
	httpClient   *http.Client
	mux          *http.ServeMux
	mu           sync.Mutex
	logMu        sync.Mutex
	logFile      *os.File
	status       string
	logs         []string
	results      []TrialResult
	clients      map[chan string]struct{}
	running      bool
	current      map[string]State
	history      map[string][]State
	runCancel    context.CancelFunc
	timerStart   map[string]time.Time
	timerElapsed map[string]time.Duration
	matchResult  map[string]any
}

func NewServer(o ServerOptions) (*Server, error) {
	if o.Config == nil {
		return nil, fmt.Errorf("challenge config is required")
	}
	if strings.TrimSpace(o.Endpoint) == "" {
		return nil, fmt.Errorf("backend endpoint is required")
	}
	logFile, err := os.OpenFile("induction-challenge.log", os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return nil, fmt.Errorf("open challenge log: %w", err)
	}
	s := &Server{cfg: o.Config, endpoint: o.Endpoint, httpClient: o.HTTPClient, status: "idle", clients: map[chan string]struct{}{}, current: map[string]State{}, history: map[string][]State{}, timerStart: map[string]time.Time{}, timerElapsed: map[string]time.Duration{}, matchResult: map[string]any{}, logFile: logFile, mux: http.NewServeMux()}
	s.routes()
	return s, nil
}
func (s *Server) Handler() http.Handler { return s.mux }
func (s *Server) routes() {
	s.mux.HandleFunc("/", s.index)
	s.mux.HandleFunc("/app.js", s.script)
	s.mux.HandleFunc("/spectator.css", s.styles)
	s.mux.HandleFunc("/api/challenge", s.challenge)
	s.mux.HandleFunc("/api/models", s.modelsAPI)
	s.mux.HandleFunc("/api/state", s.state)
	s.mux.HandleFunc("/api/results", s.resultsAPI)
	s.mux.HandleFunc("/api/start", s.start)
	s.mux.HandleFunc("/api/events", s.events)
	s.mux.HandleFunc("/api/replay", s.replay)
	s.mux.HandleFunc("/api/stop", s.stop)
}
func (s *Server) resultsAPI(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	writeJSON(w, map[string]any{"status": s.status, "results": s.resultSummary()})
}
func (s *Server) index(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(indexHTML))
}
func (s *Server) script(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	_, _ = w.Write([]byte(appJS))
}
func (s *Server) styles(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	_, _ = w.Write([]byte(spectatorCSS))
}
func (s *Server) challenge(w http.ResponseWriter, r *http.Request) {
	type model struct {
		AgentID         string `json:"agentId,omitempty"`
		DecisionModel   string `json:"decisionModel,omitempty"`
		ChallengerModel string `json:"challengerModel,omitempty"`
	}
	out := struct {
		ID            string  `json:"id"`
		Name          string  `json:"name"`
		Domain        string  `json:"domain"`
		DecisionModel string  `json:"decisionModel,omitempty"`
		Models        []model `json:"models"`
		Rounds        int     `json:"rounds"`
		Actions       int     `json:"actions"`
	}{ID: s.cfg.Metadata.ID, Name: s.cfg.Metadata.Name, Domain: s.cfg.Metadata.Domain, DecisionModel: s.cfg.DecisionModel, Models: nil, Rounds: s.cfg.Simulation.Rounds, Actions: len(s.cfg.Actions)}
	for _, m := range s.cfg.Models {
		out.Models = append(out.Models, model{m.AgentID, m.DecisionModel, m.ChallengerModel})
	}
	writeJSON(w, out)
}
func (s *Server) modelsAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	endpoint := s.endpoint
	if strings.TrimSpace(s.cfg.LlamaCppEndpoint) != "" {
		endpoint = strings.TrimSpace(s.cfg.LlamaCppEndpoint)
	}
	client := induction.NewClient(r.Context(), endpoint, induction.WithHTTPClient(s.httpClient), induction.WithMaxModels(1))
	catalog, err := client.ListModelCatalog(r.Context())
	if err != nil {
		writeJSONStatus(w, http.StatusBadGateway, map[string]any{"error": err.Error(), "models": []any{}})
		return
	}
	writeJSON(w, map[string]any{"models": catalog})
}
func (s *Server) state(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	current := map[string]any{}
	for model, state := range s.current {
		current[model] = stateJSON(state)
	}
	timers := map[string]any{}
	now := time.Now()
	for model, start := range s.timerStart {
		elapsed := s.timerElapsed[model]
		running := elapsed == 0 && s.running && s.status == "running"
		if running {
			elapsed = now.Sub(start)
		}
		timers[model] = map[string]any{"startedAt": start, "elapsedMs": elapsed.Milliseconds(), "running": running}
	}
	writeJSON(w, map[string]any{"status": s.status, "logs": append([]string(nil), s.logs...), "results": s.resultSummary(), "current": current, "timers": timers, "matchResult": s.matchResult})
}
func (s *Server) resultSummary() []map[string]any {
	out := make([]map[string]any, 0, len(s.results))
	for _, r := range s.results {
		outcome := "completed"
		if r.Failed != nil {
			outcome = "failed"
		} else if r.State.Terminated {
			outcome = r.State.Reason
			if outcome == "" {
				outcome = "terminated"
			}
		}
		out = append(out, map[string]any{"model": r.Model, "score": r.Score, "rounds": r.Rounds, "failed": r.FailedString(), "outcome": outcome, "survived": !r.State.Terminated})
	}
	return out
}
func (s *Server) start(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var request struct {
		ChallengerModels []string `json:"challengerModels"`
		DecisionModel    string   `json:"decisionModel"`
	}
	if r.Body != nil {
		if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&request); err != nil && err != io.EOF {
			writeJSONStatus(w, http.StatusBadRequest, map[string]string{"error": "invalid start request: " + err.Error()})
			return
		}
	}
	for i := range request.ChallengerModels {
		request.ChallengerModels[i] = strings.TrimSpace(request.ChallengerModels[i])
	}
	if len(request.ChallengerModels) != 0 && (len(request.ChallengerModels) != len(s.cfg.Models) || request.ChallengerModels[0] == "" || request.ChallengerModels[1] == "" || request.ChallengerModels[0] == request.ChallengerModels[1]) {
		writeJSONStatus(w, http.StatusBadRequest, map[string]string{"error": "challenger models must be two distinct model IDs"})
		return
	}
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		writeJSONStatus(w, http.StatusConflict, map[string]string{"error": "challenge already running"})
		return
	}
	if len(request.ChallengerModels) == len(s.cfg.Models) {
		for i, model := range request.ChallengerModels {
			s.cfg.Models[i].ChallengerModel = model
		}
	}
	if strings.TrimSpace(request.DecisionModel) != "" {
		s.cfg.DecisionModel = strings.TrimSpace(request.DecisionModel)
	}
	for i := range s.cfg.Models {
		s.cfg.Models[i].DecisionModel = s.cfg.DecisionModel
	}
	s.running = true
	s.status = "running"
	s.logs = nil
	s.results = nil
	s.current = map[string]State{}
	s.history = map[string][]State{}
	s.timerStart = map[string]time.Time{}
	s.timerElapsed = map[string]time.Duration{}
	s.matchResult = map[string]any{}
	ctx, cancel := context.WithCancel(context.Background())
	s.runCancel = cancel
	s.mu.Unlock()
	writeJSON(w, map[string]string{"status": "running"})
	go s.run(ctx)
}
func (s *Server) stop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s.mu.Lock()
	if s.runCancel != nil {
		s.runCancel()
	}
	if s.running {
		s.status = "canceled"
	}
	s.mu.Unlock()
	writeJSON(w, map[string]string{"status": "canceled"})
}
func (s *Server) run(ctx context.Context) {
	defer func() {
		s.mu.Lock()
		s.running = false
		if s.status == "running" {
			s.status = "completed"
		}
		s.mu.Unlock()
		s.broadcast("status: " + s.status)
	}()
	for index, m := range s.cfg.Models {
		started := time.Now()
		s.mu.Lock()
		s.timerStart[m.ChallengerModel] = started
		s.mu.Unlock()
		s.broadcast(fmt.Sprintf("challenge-start model=%s challenger=%d/%d", m.ChallengerModel, index+1, len(s.cfg.Models)))
		finish := func() { s.mu.Lock(); s.timerElapsed[m.ChallengerModel] = time.Since(started); s.mu.Unlock() }
		endpoint := s.endpoint
		if m.ChallengerEndpoint != "" {
			endpoint = m.ChallengerEndpoint
		}
		client := induction.NewClient(ctx, endpoint, induction.WithHTTPClient(s.httpClient), induction.WithMaxModels(1))
		if _, err := client.ListModelCatalog(ctx); err != nil {
			finish()
			s.fail(fmt.Errorf("discover challenger model %q: %w", m.ChallengerModel, err))
			return
		}
		s.broadcast(fmt.Sprintf("challenge-ready model=%s", m.ChallengerModel))
		e, err := New(s.cfg)
		if err != nil {
			finish()
			s.fail(err)
			return
		}
		helperEndpoint := s.endpoint
		if m.DecisionEndpoint != "" {
			helperEndpoint = m.DecisionEndpoint
		}
		helperClient := induction.NewClient(ctx, helperEndpoint, induction.WithHTTPClient(s.httpClient), induction.WithMaxModels(1))
		var responseFormat *induction.ResponseFormat
		if s.cfg.Inference.ChallengerResponseFormat != "" {
			responseFormat = &induction.ResponseFormat{Type: s.cfg.Inference.ChallengerResponseFormat, JSONSchema: s.cfg.Inference.ChallengerJSONSchema}
		}
		s.broadcast(fmt.Sprintf("challenge-running model=%s", m.ChallengerModel))
		result := RunTrialWithDecisionObserver(ctx, e, m.ChallengerModel, ClientDecider{Client: client, Model: m.ChallengerModel, Retries: 1, HelperClient: helperClient, HelperModel: m.DecisionModel, ResponseFormat: responseFormat, JSONSchema: s.cfg.Inference.ChallengerJSONSchema}, io.Discard, func(tr Transition) {
			s.mu.Lock()
			s.current[m.ChallengerModel] = tr.After.Clone()
			s.history[m.ChallengerModel] = append(s.history[m.ChallengerModel], tr.After.Clone())
			s.mu.Unlock()
			s.broadcast(fmt.Sprintf("snapshot model=%s round=%d action=%s score_pending state=%s", m.ChallengerModel, tr.After.Round, tr.Action, Hash(tr.After)))
		}, func(decision Decision) {
			if decision.UsedHelper {
				s.broadcast(fmt.Sprintf("decision-helper model=%s outcome=%s challenger=%s attempts=%d", decision.HelperModel, decision.HelperOutcome, m.ChallengerModel, decision.Attempts))
			}
		})
		finish()
		s.mu.Lock()
		s.results = append(s.results, result)
		s.mu.Unlock()
		if result.Failed != nil {
			s.broadcast(fmt.Sprintf("challenge-result model=%s outcome=failed reason=%s", m.ChallengerModel, result.Failed.Error()))
			s.fail(fmt.Errorf("challenger model %q failed: %w", m.ChallengerModel, result.Failed))
			return
		}
		outcome := "completed"
		if result.State.Terminated {
			outcome = result.State.Reason
			if outcome == "" {
				outcome = "terminated"
			}
		}
		s.broadcast(fmt.Sprintf("challenge-result model=%s outcome=%s score=%.6f rounds=%d", m.ChallengerModel, outcome, result.Score, result.Rounds))
	}
	s.finalizeMatch()
}
func (s *Server) finalizeMatch() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.results) != len(s.cfg.Models) || len(s.results) < 2 {
		return
	}
	a, b := s.results[0], s.results[1]
	winner := "draw"
	reason := "score_tie"
	aSurvive, bSurvive := !a.State.Terminated, !b.State.Terminated
	if aSurvive && !bSurvive {
		winner = a.Model
		reason = "survival_priority"
	} else if bSurvive && !aSurvive {
		winner = b.Model
		reason = "survival_priority"
	} else if a.Score > b.Score+s.cfg.Scoring.TieTolerance {
		winner = a.Model
		reason = "score"
	} else if b.Score > a.Score+s.cfg.Scoring.TieTolerance {
		winner = b.Model
		reason = "score"
	}
	s.matchResult = map[string]any{"status": "final", "winner": winner, "reason": reason, "modelA": a.Model, "modelB": b.Model, "scoreA": a.Score, "scoreB": b.Score, "survivedA": aSurvive, "survivedB": bSurvive}
	line := fmt.Sprintf("final-result winner=%s reason=%s scoreA=%.6f scoreB=%.6f", winner, reason, a.Score, b.Score)
	go s.broadcast(line)
}
func (s *Server) replay(w http.ResponseWriter, r *http.Request) {
	model := r.URL.Query().Get("model")
	s.mu.Lock()
	defer s.mu.Unlock()
	frames := s.history[model]
	if model == "" && len(s.cfg.Models) > 0 {
		model = s.cfg.Models[0].ChallengerModel
		frames = s.history[model]
	}
	round := -1
	if q := r.URL.Query().Get("round"); q != "" {
		if _, err := fmt.Sscan(q, &round); err != nil {
			http.Error(w, "invalid round", 400)
			return
		}
	}
	if round >= 0 && round < len(frames) {
		writeJSON(w, map[string]any{"model": model, "round": round, "state": stateJSON(frames[round])})
		return
	}
	all := make([]map[string]any, 0, len(frames))
	for i, st := range frames {
		all = append(all, map[string]any{"round": i + 1, "state": stateJSON(st)})
	}
	writeJSON(w, map[string]any{"model": model, "frames": all})
}
func (s *Server) fail(err error) {
	s.mu.Lock()
	s.status = "failed"
	s.logs = append(s.logs, "error: "+err.Error())
	s.mu.Unlock()
	s.broadcast("error: " + err.Error())
}

type logWriter struct {
	server *Server
	model  string
}

func (w logWriter) Write(p []byte) (int, error) {
	line := strings.TrimSpace(string(p))
	if line != "" {
		w.server.broadcast(line)
	}
	return len(p), nil
}
func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "stream unsupported", 500)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	ch := make(chan string, 32)
	s.mu.Lock()
	s.clients[ch] = struct{}{}
	initial := append([]string(nil), s.logs...)
	s.mu.Unlock()
	defer func() { s.mu.Lock(); delete(s.clients, ch); close(ch); s.mu.Unlock() }()
	for _, line := range initial {
		fmt.Fprintf(w, "data: %s\n\n", jsonString(line))
	}
	flusher.Flush()
	for {
		select {
		case <-r.Context().Done():
			return
		case line := <-ch:
			fmt.Fprintf(w, "data: %s\n\n", jsonString(line))
			flusher.Flush()
		}
	}
}
func (s *Server) broadcast(line string) {
	s.logMu.Lock()
	if s.logFile != nil {
		_, _ = fmt.Fprintln(s.logFile, line)
		_ = s.logFile.Sync()
	}
	s.logMu.Unlock()
	s.mu.Lock()
	s.logs = append(s.logs, line)
	for ch := range s.clients {
		select {
		case ch <- line:
		default:
		}
	}
	s.mu.Unlock()
}
func (s *Server) ListenAndServe(ctx context.Context, host string, port int) error {
	defer func() {
		s.logMu.Lock()
		if s.logFile != nil {
			_ = s.logFile.Close()
			s.logFile = nil
		}
		s.logMu.Unlock()
	}()
	if host == "" {
		host = s.cfg.Server.Host
	}
	if host == "" {
		host = "127.0.0.1"
	}
	if port == 0 {
		port = s.cfg.Server.Port
	}
	if port == 0 {
		port = 8090
	}
	ln, err := net.Listen("tcp", fmt.Sprintf("%s:%d", host, port))
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: s.mux}
	go func() { <-ctx.Done(); _ = srv.Shutdown(context.Background()) }()
	err = srv.Serve(ln)
	if err == http.ErrServerClosed {
		return nil
	}
	return err
}
func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
func writeJSONStatus(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func jsonString(s string) string { b, _ := json.Marshal(s); return string(b) }
func stateJSON(s State) map[string]any {
	values := map[string]any{}
	for k, v := range s.Values {
		if v.IsBool {
			values[k] = v.Bool
		} else {
			values[k] = v.Number
		}
	}
	return map[string]any{"round": s.Round, "terminated": s.Terminated, "reason": s.Reason, "values": values}
}
func (r TrialResult) FailedString() any {
	if r.Failed == nil {
		return nil
	}
	return r.Failed.Error()
}
