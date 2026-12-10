package challenges

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"time"

	"gopkg.in/yaml.v3"
)

type TrialResult struct {
	Model  string
	Seed   int64
	State  State
	Score  float64
	Rounds int
	Failed error
}
type RoundRecord struct {
	SchemaVersion int                `json:"schemaVersion"`
	TrialID       string             `json:"trialId"`
	Round         int                `json:"round"`
	Pre           State              `json:"pre"`
	Post          State              `json:"post"`
	Action        string             `json:"action"`
	Deltas        map[string]float64 `json:"deltas"`
	StateHash     string             `json:"stateHash"`
}
type PairResult struct {
	ModelA string  `json:"modelA"`
	ModelB string  `json:"modelB"`
	Seed   int64   `json:"seed"`
	Winner string  `json:"winner"`
	ScoreA float64 `json:"scoreA"`
	ScoreB float64 `json:"scoreB"`
}
type Ranking struct {
	Model        string  `json:"model"`
	Points       float64 `json:"points"`
	MeanScore    float64 `json:"meanScore"`
	SurvivalRate float64 `json:"survivalRate"`
	Wins         int     `json:"wins"`
	Draws        int     `json:"draws"`
	Losses       int     `json:"losses"`
	Samples      int     `json:"samples"`
}
type FleetResult struct {
	RunID        string        `json:"runId"`
	Trials       []TrialResult `json:"-"`
	Pairwise     []PairResult  `json:"pairwise"`
	Rankings     []Ranking     `json:"rankings"`
	ArtifactRoot string        `json:"artifactRoot"`
}

func Variant(c *Config, seed int64) (*Config, error) {
	b, err := yaml.Marshal(c)
	if err != nil {
		return nil, err
	}
	v, err := Parse(b)
	if err != nil {
		return nil, err
	}
	x := uint64(seed) + 0x9e3779b97f4a7c15
	x ^= x >> 30
	x *= 0xbf58476d1ce4e5b9
	x ^= x >> 27
	x *= 0x94d049bb133111eb
	x ^= x >> 31
	if ore, ok := v.Variables["ore"]; ok {
		if n, ok := number(ore.Initial); ok {
			ore.Initial = n + float64(int64(x%21)-10)
			v.Variables["ore"] = ore
		}
	}
	if amb, ok := v.Variables["ambient"]; ok {
		if n, ok := number(amb.Initial); ok {
			amb.Initial = n + float64(int64((x>>8)%11)-5)
			v.Variables["ambient"] = amb
		}
	}
	return v, nil
}

func RunTrial(ctx context.Context, e *Engine, model string, d Decider, out io.Writer) TrialResult {
	return RunTrialWithObserver(ctx, e, model, d, out, nil)
}
func RunTrialWithObserver(ctx context.Context, e *Engine, model string, d Decider, out io.Writer, observe func(Transition)) TrialResult {
	return RunTrialWithDecisionObserver(ctx, e, model, d, out, observe, nil)
}
func RunTrialWithDecisionObserver(ctx context.Context, e *Engine, model string, d Decider, out io.Writer, observe func(Transition), decisionObserve func(Decision)) TrialResult {
	state := e.Initial()
	for state.Round < e.Config.Simulation.Rounds && !state.Terminated {
		var err error
		state, err = e.Prepare(state)
		if err != nil {
			return TrialResult{Model: model, State: state, Rounds: state.Round, Failed: err}
		}
		legal := e.LegalActions(state)
		if len(legal) == 0 {
			return TrialResult{Model: model, State: state, Rounds: state.Round, Failed: fmt.Errorf("no legal actions at round %d", state.Round)}
		}
		action := "wait"
		if len(legal) > 1 {
			decision, err := d.Decide(ctx, e.Observation(state, legal), "Choose exactly one legal reactor action.", legal)
			if decisionObserve != nil {
				decisionObserve(decision)
			}
			if err != nil {
				return TrialResult{Model: model, State: state, Rounds: state.Round, Failed: err}
			}
			action = decision.ActionID
		}
		tr, err := e.Step(state, action)
		if err != nil {
			return TrialResult{Model: model, State: state, Rounds: state.Round, Failed: err}
		}
		state = tr.After
		if observe != nil {
			observe(tr)
		}
		if out != nil {
			_, _ = fmt.Fprintf(out, "model=%s round=%d action=%s state=%s\n", model, state.Round, action, Hash(state))
		}
	}
	score, err := e.Score(state)
	return TrialResult{Model: model, State: state, Score: score, Rounds: state.Round, Failed: err}
}

func RunFleet(ctx context.Context, c *Config, decider func(ModelSpec) Decider) (*FleetResult, error) {
	if c == nil {
		return nil, fmt.Errorf("config is required")
	}
	seeds := append([]int64(nil), c.Tournament.Seeds...)
	if len(seeds) == 0 {
		seeds = []int64{42}
	}
	runID := fmt.Sprintf("%s-%d", c.Metadata.ID, time.Now().UnixNano())
	root := c.Artifacts.Root
	if root == "" {
		root = ".induction/challenges"
	}
	root = filepath.Join(root, runID)
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil, err
	}
	out := &FleetResult{RunID: runID, ArtifactRoot: root}
	if err := writeAtomic(filepath.Join(root, "manifest.json"), map[string]any{"schemaVersion": 1, "runId": runID, "challenge": c.Metadata.ID, "models": c.Models, "seeds": seeds, "startedAt": time.Now().UTC()}); err != nil {
		return nil, err
	}
	for _, seed := range seeds {
		variant, err := Variant(c, seed)
		if err != nil {
			return nil, err
		}
		for _, spec := range c.Models {
			e, err := New(variant)
			if err != nil {
				return nil, err
			}
			model := spec.ChallengerModel
			safe := safeKey(model)
			dir := filepath.Join(root, "trials", safe, fmt.Sprint(seed))
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return nil, err
			}
			file, err := os.OpenFile(filepath.Join(dir, "rounds.jsonl"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
			if err != nil {
				return nil, err
			}
			trialID := fmt.Sprintf("%s-%d-%s", runID, seed, safe)
			result := RunTrialWithObserver(ctx, e, model, decider(spec), io.Discard, func(tr Transition) {
				_ = json.NewEncoder(file).Encode(RoundRecord{SchemaVersion: 1, TrialID: trialID, Round: tr.After.Round, Pre: tr.Before, Post: tr.After, Action: tr.Action, Deltas: tr.Deltas, StateHash: Hash(tr.After)})
			})
			_ = file.Close()
			result.Seed = seed
			out.Trials = append(out.Trials, result)
			if err := writeAtomic(filepath.Join(dir, "summary.json"), map[string]any{"model": model, "seed": seed, "score": result.Score, "rounds": result.Rounds, "failed": result.FailedString()}); err != nil {
				return nil, err
			}
			if result.Failed != nil {
				return out, fmt.Errorf("fleet trial %s/%d: %w", model, seed, result.Failed)
			}
		}
	}
	for i, a := range c.Models {
		for j := i + 1; j < len(c.Models); j++ {
			for _, seed := range seeds {
				ra, oka := findTrial(out.Trials, a.ChallengerModel, seed)
				rb, okb := findTrial(out.Trials, c.Models[j].ChallengerModel, seed)
				if !oka || !okb {
					continue
				}
				winner := "draw"
				if ra.Score > rb.Score+c.Scoring.TieTolerance {
					winner = a.ChallengerModel
				} else if rb.Score > ra.Score+c.Scoring.TieTolerance {
					winner = c.Models[j].ChallengerModel
				}
				out.Pairwise = append(out.Pairwise, PairResult{ModelA: a.ChallengerModel, ModelB: c.Models[j].ChallengerModel, Seed: seed, Winner: winner, ScoreA: ra.Score, ScoreB: rb.Score})
			}
		}
	}
	out.Rankings = rankFleet(out.Pairwise, out.Trials)
	if err := writeAtomic(filepath.Join(root, "pairwise.json"), out.Pairwise); err != nil {
		return nil, err
	}
	if err := writeAtomic(filepath.Join(root, "rankings.json"), out.Rankings); err != nil {
		return nil, err
	}
	return out, nil
}
func findTrial(ts []TrialResult, model string, seed int64) (TrialResult, bool) {
	for _, t := range ts {
		if t.Model == model && t.Seed == seed {
			return t, true
		}
	}
	return TrialResult{}, false
}
func rankFleet(pairs []PairResult, trials []TrialResult) []Ranking {
	m := map[string]*Ranking{}
	for _, t := range trials {
		if _, ok := m[t.Model]; !ok {
			m[t.Model] = &Ranking{Model: t.Model}
		}
		m[t.Model].MeanScore += t.Score
		m[t.Model].Samples++
		if !t.State.Terminated {
			m[t.Model].SurvivalRate++
		}
	}
	for _, r := range m {
		if r.Samples > 0 {
			r.MeanScore /= float64(r.Samples)
			r.SurvivalRate /= float64(r.Samples)
		}
	}
	for _, p := range pairs {
		a, b := m[p.ModelA], m[p.ModelB]
		switch p.Winner {
		case p.ModelA:
			a.Points++
			a.Wins++
			b.Losses++
		case p.ModelB:
			b.Points++
			b.Wins++
			a.Losses++
		default:
			a.Points += .5
			b.Points += .5
			a.Draws++
			b.Draws++
		}
	}
	out := make([]Ranking, 0, len(m))
	for _, r := range m {
		out = append(out, *r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Points != out[j].Points {
			return out[i].Points > out[j].Points
		}
		if out[i].MeanScore != out[j].MeanScore {
			return out[i].MeanScore > out[j].MeanScore
		}
		return out[i].Model < out[j].Model
	})
	return out
}
func safeKey(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:8]) }
func writeAtomic(path string, v any) error {
	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	err = json.NewEncoder(f).Encode(v)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}
