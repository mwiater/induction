package challenges

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"sort"
	"strings"
)

type State struct {
	Values      map[string]Value
	Round       int
	Terminated  bool
	Reason      string
	Initialized bool
}

func (s State) Clone() State {
	v := map[string]Value{}
	for k, x := range s.Values {
		v[k] = x
	}
	return State{Values: v, Round: s.Round, Terminated: s.Terminated, Reason: s.Reason, Initialized: s.Initialized}
}

type Transition struct {
	Action        string
	Before, After State
	Deltas        map[string]float64
	Forced        bool
	Invalid       bool
	Error         string
}
type Engine struct {
	Config       *Config
	initial      State
	initialScore float64
}

func New(c *Config) (*Engine, error) {
	if c == nil {
		return nil, fmt.Errorf("config is required")
	}
	s := State{Values: map[string]Value{}}
	for id, v := range c.Variables {
		if v.Type == "boolean" {
			b, ok := v.Initial.(bool)
			if !ok {
				return nil, fmt.Errorf("variable %q initial must be boolean", id)
			}
			s.Values[id] = Value{IsBool: true, Bool: b}
		} else {
			n, ok := number(v.Initial)
			if !ok {
				return nil, fmt.Errorf("variable %q initial is not numeric", id)
			}
			s.Values[id] = Value{Number: n}
		}
	}
	e := &Engine{Config: c, initial: s}
	env := e.derived(s)
	if c.Scoring.InitialExpression != "" {
		x, err := Eval(c.Scoring.InitialExpression, env)
		if err != nil {
			return nil, err
		}
		e.initialScore = x.Number
	} else if x, err := Eval(c.Scoring.Expression, env); err == nil && !x.IsBool {
		e.initialScore = x.Number
	}
	return e, nil
}
func (e *Engine) Initial() State { return e.initial.Clone() }
func (e *Engine) apply(st *State, effects []Effect) error {
	base := st.Clone()
	next := st.Clone()
	writes := map[string]bool{}
	for _, x := range effects {
		switch x.Op {
		case "terminate":
			next.Terminated = true
			next.Reason = x.Value
			continue
		case "enable", "disable":
			if writes[x.Target] {
				return fmt.Errorf("duplicate effect target %q", x.Target)
			}
			writes[x.Target] = true
			next.Values[x.Target] = Value{IsBool: true, Bool: x.Op == "enable"}
			continue
		}
		if x.Op == "transfer" {
			parts := strings.Split(x.Target, "->")
			if len(parts) != 2 {
				return fmt.Errorf("transfer target must be source->destination")
			}
			rhs, err := Eval(x.Value, e.derived(base))
			if err != nil {
				return err
			}
			from, to := strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])
			fv, ok := base.Values[from]
			tv, tok := base.Values[to]
			if !ok || !tok || fv.IsBool || tv.IsBool {
				return fmt.Errorf("transfer targets must be numeric variables")
			}
			if writes[from] || writes[to] {
				return fmt.Errorf("duplicate effect target in transfer")
			}
			writes[from], writes[to] = true, true
			if fv.Number < rhs.Number {
				return fmt.Errorf("transfer exceeds source %q", from)
			}
			next.Values[from] = Value{Number: fv.Number - rhs.Number}
			next.Values[to] = Value{Number: tv.Number + rhs.Number}
			continue
		}
		v, ok := base.Values[x.Target]
		if !ok {
			return fmt.Errorf("unknown target %q", x.Target)
		}
		if writes[x.Target] {
			return fmt.Errorf("duplicate effect target %q", x.Target)
		}
		writes[x.Target] = true
		rhs, err := Eval(x.Value, e.derived(base))
		if err != nil {
			return err
		}
		if v.IsBool || rhs.IsBool {
			if x.Op != "set" || !rhs.IsBool {
				return fmt.Errorf("boolean effect %q requires boolean set", x.Target)
			}
			next.Values[x.Target] = rhs
			continue
		}
		n := rhs.Number
		if x.Op == "increment" {
			n = v.Number + rhs.Number
		}
		if x.Op == "decrement" {
			n = v.Number - rhs.Number
		}
		next.Values[x.Target] = Value{Number: n}
	}
	if err := e.bounds(next); err != nil {
		return err
	}
	*st = next
	return nil
}
func (e *Engine) bounds(s State) error {
	for id, v := range s.Values {
		if v.IsBool {
			continue
		}
		def := e.Config.Variables[id]
		if def.Min != nil && v.Number < *def.Min-1e-9 || def.Max != nil && v.Number > *def.Max+1e-9 {
			return fmt.Errorf("variable %q outside bounds", id)
		}
		if def.Type == "integer" && math.Abs(v.Number-math.Round(v.Number)) > 1e-9 {
			return fmt.Errorf("integer variable %q is fractional", id)
		}
		if !finite(v.Number) {
			return fmt.Errorf("variable %q is non-finite", id)
		}
	}
	return nil
}
func (e *Engine) derived(s State) map[string]Value {
	out := map[string]Value{}
	for k, v := range s.Values {
		out[k] = v
	}
	keys := make([]string, 0, len(e.Config.Derived))
	for k := range e.Config.Derived {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if v, err := Eval(e.Config.Derived[k], out); err == nil {
			out[k] = v
		}
	}
	return out
}
func (e *Engine) legal(s State) []Action {
	env := e.derived(s)
	out := []Action{}
	for _, a := range e.Config.Actions {
		v, err := Eval(a.When, env)
		if err == nil && v.truth() {
			out = append(out, a)
		}
	}
	return out
}

// Prepare applies start/round-start rules and scheduled events before the
// next observation. It is idempotent for each committed round.
func (e *Engine) Prepare(st State) (State, error) {
	if st.Terminated {
		return st, nil
	}
	if !st.Initialized {
		for _, r := range e.Config.Rules {
			if r.Trigger == "on_start" {
				if err := e.apply(&st, r.Effects); err != nil {
					return st, err
				}
			}
		}
		st.Initialized = true
	}
	nextRound := st.Round + 1
	for _, r := range e.Config.Rules {
		if r.Trigger == "on_round_start" || r.Trigger == "on_interval" && r.Every > 0 && nextRound%r.Every == 0 {
			if r.When != "" {
				v, err := Eval(r.When, e.derived(st))
				if err != nil {
					return st, err
				}
				if !v.truth() {
					continue
				}
			}
			if err := e.apply(&st, r.Effects); err != nil {
				return st, err
			}
		}
	}
	for _, ev := range e.Config.Events {
		if ev.Round == nextRound {
			if err := e.apply(&st, ev.Effects); err != nil {
				return st, err
			}
		}
	}
	return st, nil
}

// LegalActions returns a copy of the currently legal configured actions.
func (e *Engine) LegalActions(s State) []Action { return append([]Action(nil), e.legal(s)...) }
func (e *Engine) Step(st State, action string) (Transition, error) {
	before := st.Clone()
	if st.Terminated {
		return Transition{Before: before, After: st, Action: action}, nil
	}
	var a *Action
	for i := range e.Config.Actions {
		if e.Config.Actions[i].ID == action {
			a = &e.Config.Actions[i]
			break
		}
	}
	tr := Transition{Action: action, Before: before, After: st.Clone(), Deltas: map[string]float64{}}
	if a == nil {
		return tr, fmt.Errorf("unknown action %q", action)
	}
	legal := false
	for _, x := range e.legal(st) {
		if x.ID == action {
			legal = true
		}
	}
	if !legal {
		tr.Invalid = true
		wait := "wait"
		return e.Step(st, wait)
	}
	if err := e.apply(&st, a.Effects); err != nil {
		return tr, err
	}
	for _, r := range e.Config.Rules {
		if r.Trigger != "on_action" && r.Trigger != "on_threshold" {
			continue
		}
		beforeRule := st.Clone()
		if r.When != "" {
			v, err := Eval(r.When, e.derived(st))
			if err != nil {
				return tr, err
			}
			if !v.truth() {
				continue
			}
		}
		if r.Trigger == "on_threshold" {
			old, err := Eval(r.When, e.derived(beforeRule))
			if err != nil {
				return tr, err
			}
			now, err := Eval(r.When, e.derived(st))
			if err != nil {
				return tr, err
			}
			if old.truth() || !now.truth() {
				continue
			}
		}
		if err := e.apply(&st, r.Effects); err != nil {
			return tr, err
		}
	}
	st.Round++
	for _, r := range e.Config.Rules {
		if r.Trigger != "on_round_end" && r.Trigger != "on_interval" {
			continue
		}
		if r.Trigger == "on_interval" && (r.Every <= 0 || st.Round%r.Every != 0) {
			continue
		}
		if err := e.apply(&st, r.Effects); err != nil {
			return tr, err
		}
	}
	env := e.derived(st)
	for _, term := range e.Config.Termination {
		v, err := Eval(term.When, env)
		if err != nil {
			return tr, err
		}
		if v.truth() {
			st.Terminated = true
			st.Reason = term.Reason
			break
		}
	}
	if st.Terminated {
		for _, r := range e.Config.Rules {
			if r.Trigger == "on_end" {
				if err := e.apply(&st, r.Effects); err != nil {
					return tr, err
				}
			}
		}
	}
	tr.After = st.Clone()
	for k, v := range st.Values {
		if v.IsBool {
			continue
		}
		tr.Deltas[k] = v.Number - before.Values[k].Number
	}
	return tr, nil
}
func (e *Engine) Score(s State) (float64, error) {
	env := e.derived(s)
	v, err := Eval(e.Config.Scoring.Expression, env)
	if err != nil {
		return 0, err
	}
	if v.IsBool {
		return 0, fmt.Errorf("score expression must be numeric")
	}
	return round(v.Number - e.initialScore), nil
}
func round(v float64) float64 { return math.Round(v*1e6) / 1e6 }
func Hash(s State) string {
	h := sha256.New()
	keys := make([]string, 0, len(s.Values))
	for k := range s.Values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(h, "%s=%s;", k, s.Values[k].String())
	}
	fmt.Fprintf(h, "round=%d;term=%t;initialized=%t", s.Round, s.Terminated, s.Initialized)
	return hex.EncodeToString(h.Sum(nil))
}
func (e *Engine) Observation(s State, candidates []Action) string {
	env := e.derived(s)
	var b strings.Builder
	fmt.Fprintf(&b, "Challenge: %s\nRound: %d/%d\nObjective: execute one action, survive, and maximize configured score.\n", e.Config.Metadata.Name, s.Round, e.Config.Simulation.Rounds)
	keys := make([]string, 0, len(env))
	for k := range env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(&b, "%s=%s\n", k, env[k].String())
	}
	b.WriteString("Legal actions:\n")
	for _, a := range candidates {
		fmt.Fprintf(&b, "- %s: %s\n", a.ID, a.Label)
	}
	b.WriteString("After the action, configured automatic rules and scheduled public events are applied. Survival has configured priority in final comparison. Choose exactly one action label.")
	return b.String()
}
