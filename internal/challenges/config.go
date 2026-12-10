package challenges

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

const maxConfigBytes = 2 << 20

type Config struct {
	Version             int                 `yaml:"version"`
	BackendConfig       string              `yaml:"backendConfig,omitempty"`
	LlamaCppEndpoint    string              `yaml:"llamacppEndpoint,omitempty"`
	Challenge           string              `yaml:"challenge,omitempty"`
	Server              ChallengeServer     `yaml:"server,omitempty"`
	Metadata            Metadata            `yaml:"metadata"`
	DecisionModel       string              `yaml:"decisionModel,omitempty"`
	DecisionEndpoint    string              `yaml:"decisionEndpoint,omitempty"`
	DecisionModelUIName string              `yaml:"decisionModelUIName,omitempty"`
	Models              []ModelSpec         `yaml:"models"`
	Inference           ChallengeInference  `yaml:"inference,omitempty"`
	Simulation          Simulation          `yaml:"simulation"`
	Variables           map[string]Variable `yaml:"variables"`
	Derived             map[string]string   `yaml:"derived"`
	Actions             []Action            `yaml:"actions"`
	Rules               []Rule              `yaml:"rules"`
	Events              []Event             `yaml:"events"`
	Observation         Observation         `yaml:"observation"`
	Objectives          []Objective         `yaml:"objectives"`
	Scoring             Scoring             `yaml:"scoring"`
	Termination         []Termination       `yaml:"termination"`
	Visualization       Visualization       `yaml:"visualization"`
	Tournament          Tournament          `yaml:"tournament"`
	Metrics             []string            `yaml:"metrics"`
	Artifacts           Artifacts           `yaml:"artifacts"`
	Resources           map[string]any      `yaml:"resources,omitempty"`
	Components          map[string]any      `yaml:"components,omitempty"`
	Connections         map[string]any      `yaml:"connections,omitempty"`
}
type ChallengeServer struct {
	Host   string `yaml:"host,omitempty"`
	Port   int    `yaml:"port,omitempty"`
	NoOpen bool   `yaml:"noOpen,omitempty"`
}
type ChallengeInference struct {
	TimeoutMs                int            `yaml:"timeoutMs,omitempty"`
	CommunicationMaxTokens   int            `yaml:"communicationMaxTokens,omitempty"`
	CommunicationTemperature float64        `yaml:"communicationTemperature,omitempty"`
	ChallengerResponseFormat string         `yaml:"challengerResponseFormat,omitempty"`
	ChallengerJSONSchema     map[string]any `yaml:"challengerJSONSchema,omitempty"`
}
type ModelSpec struct {
	AgentID               string `yaml:"agentId,omitempty"`
	DecisionEndpoint      string `yaml:"decisionEndpoint,omitempty"`
	DecisionModel         string `yaml:"decisionModel,omitempty"`
	DecisionUIName        string `yaml:"decisionUIName,omitempty"`
	ChallengerEndpoint    string `yaml:"challengerEndpoint,omitempty"`
	ChallengerModel       string `yaml:"challengerModel,omitempty"`
	ChallengerModelUIName string `yaml:"challengerModelUIName,omitempty"`
	CommunicationEndpoint string `yaml:"communicationEndpoint,omitempty"`
	CommunicationModel    string `yaml:"communicationModel,omitempty"`
	CommunicationUIName   string `yaml:"communicationUIName,omitempty"`
}

// UnmarshalYAML accepts the original shorthand model list as well as the
// playground-compatible assignment object.
func (m *ModelSpec) UnmarshalYAML(value *yaml.Node) error {
	if value.Kind == yaml.ScalarNode {
		m.DecisionModel = strings.TrimSpace(value.Value)
		m.ChallengerModel = m.DecisionModel
		return nil
	}
	type plain ModelSpec
	var decoded plain
	if err := value.Decode(&decoded); err != nil {
		return err
	}
	*m = ModelSpec(decoded)
	return nil
}

type Metadata struct {
	ID     string `yaml:"id"`
	Name   string `yaml:"name"`
	Domain string `yaml:"domain"`
}
type Simulation struct {
	Rounds           int    `yaml:"rounds"`
	ActionsPerRound  int    `yaml:"actions_per_round"`
	Mode             string `yaml:"mode"`
	RandomizeOptions bool   `yaml:"randomize_option_order"`
	Variants         bool   `yaml:"variants"`
}
type Variable struct {
	Type    string   `yaml:"type"`
	Initial any      `yaml:"initial"`
	Min     *float64 `yaml:"min"`
	Max     *float64 `yaml:"max"`
	Unit    string   `yaml:"unit,omitempty"`
}
type Action struct {
	ID      string   `yaml:"id"`
	Label   string   `yaml:"label"`
	When    string   `yaml:"when"`
	Effects []Effect `yaml:"effects"`
}
type Effect struct {
	Op     string `yaml:"op"`
	Target string `yaml:"target"`
	Value  string `yaml:"value,omitempty"`
}
type Rule struct {
	ID      string   `yaml:"id"`
	Trigger string   `yaml:"trigger"`
	Every   int      `yaml:"every,omitempty"`
	When    string   `yaml:"when,omitempty"`
	Effects []Effect `yaml:"effects"`
}
type Event struct {
	ID      string   `yaml:"id,omitempty"`
	Round   int      `yaml:"round"`
	Label   string   `yaml:"label,omitempty"`
	Effects []Effect `yaml:"effects"`
}
type Observation struct {
	IncludeRules   bool   `yaml:"include_rules"`
	IncludeDerived bool   `yaml:"include_derived"`
	Template       string `yaml:"template,omitempty"`
}
type Objective struct {
	ID         string `yaml:"id"`
	Expression string `yaml:"expression"`
}
type Scoring struct {
	Expression        string  `yaml:"expression"`
	InitialExpression string  `yaml:"initial_expression,omitempty"`
	TieTolerance      float64 `yaml:"tie_tolerance"`
	SurvivalFirst     bool    `yaml:"survival_first"`
	SurvivalObjective string  `yaml:"survival_objective,omitempty"`
}
type Termination struct {
	When   string `yaml:"when"`
	Reason string `yaml:"reason"`
}
type Visualization struct {
	Theme      string            `yaml:"theme,omitempty"`
	Components []VisualComponent `yaml:"components"`
	Layout     map[string]any    `yaml:"layout,omitempty"`
	Animation  VisualAnimation   `yaml:"animation,omitempty"`
	Effects    []VisualEffect    `yaml:"effects,omitempty"`
}
type VisualComponent struct {
	ID        string         `yaml:"id"`
	Type      string         `yaml:"type"`
	Bind      string         `yaml:"bind,omitempty"`
	Label     string         `yaml:"label,omitempty"`
	Min       *float64       `yaml:"min,omitempty"`
	Max       *float64       `yaml:"max,omitempty"`
	Warning   *float64       `yaml:"warning,omitempty"`
	X         float64        `yaml:"x,omitempty"`
	Y         float64        `yaml:"y,omitempty"`
	Width     float64        `yaml:"width,omitempty"`
	Height    float64        `yaml:"height,omitempty"`
	Source    string         `yaml:"source,omitempty"`
	Target    string         `yaml:"target,omitempty"`
	Color     string         `yaml:"color,omitempty"`
	Animation map[string]any `yaml:"animation,omitempty"`
	Glow      map[string]any `yaml:"glow,omitempty"`
}
type VisualAnimation struct {
	TransitionMs         int    `yaml:"transition_ms,omitempty"`
	EventMs              int    `yaml:"event_ms,omitempty"`
	MaxParticlesPerPipe  int    `yaml:"max_particles_per_pipe,omitempty"`
	MaxParticlesPerScene int    `yaml:"max_particles_per_scene,omitempty"`
	ReducedMotion        string `yaml:"reduced_motion,omitempty"`
}
type VisualEffect struct {
	ID         string   `yaml:"id"`
	Trigger    string   `yaml:"trigger"`
	Bind       string   `yaml:"bind,omitempty"`
	Threshold  *float64 `yaml:"threshold,omitempty"`
	Comparison string   `yaml:"comparison,omitempty"`
	Target     string   `yaml:"target,omitempty"`
	Style      string   `yaml:"style"`
	Reason     string   `yaml:"reason,omitempty"`
	Result     string   `yaml:"result,omitempty"`
}
type Tournament struct {
	Mode    string  `yaml:"mode"`
	Seeds   []int64 `yaml:"seeds"`
	Repeats int     `yaml:"repeats,omitempty"`
}
type Artifacts struct {
	Root   string `yaml:"root,omitempty"`
	Retain bool   `yaml:"retain,omitempty"`
}

func Load(path string) (*Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	c, err := Parse(b)
	if err != nil {
		return nil, fmt.Errorf("validate challenge config %q: %w", path, err)
	}
	return c, nil
}
func Parse(b []byte) (*Config, error) {
	if len(b) == 0 || len(b) > maxConfigBytes {
		return nil, fmt.Errorf("configuration must be between 1 byte and %d bytes", maxConfigBytes)
	}
	var root yaml.Node
	d := yaml.NewDecoder(bytes.NewReader(b))
	if err := d.Decode(&root); err != nil {
		return nil, fmt.Errorf("decode YAML: %w", err)
	}
	if err := duplicates(&root); err != nil {
		return nil, err
	}
	var c Config
	d = yaml.NewDecoder(bytes.NewReader(b))
	d.KnownFields(true)
	if err := d.Decode(&c); err != nil {
		return nil, fmt.Errorf("unknown or invalid field: %w", err)
	}
	if err := c.Validate(); err != nil {
		return nil, err
	}
	return &c, nil
}
func duplicates(n *yaml.Node) error {
	if n == nil {
		return nil
	}
	if n.Kind == yaml.MappingNode {
		seen := map[string]bool{}
		for i := 0; i < len(n.Content); i += 2 {
			k := n.Content[i].Value
			if seen[k] {
				return fmt.Errorf("duplicate YAML key %q", k)
			}
			seen[k] = true
		}
	}
	for _, x := range n.Content {
		if err := duplicates(x); err != nil {
			return err
		}
	}
	return nil
}
func (c *Config) Validate() error {
	if c.Version != 1 {
		return fmt.Errorf("version must be 1")
	}
	if c.Metadata.ID == "" {
		return fmt.Errorf("metadata.id is required")
	}
	if len(c.Models) != 2 {
		return fmt.Errorf("models must contain exactly two assignments")
	}
	for i := range c.Models {
		if c.Models[i].DecisionModel == "" {
			c.Models[i].DecisionModel = c.DecisionModel
		}
		if c.Models[i].DecisionEndpoint == "" {
			c.Models[i].DecisionEndpoint = c.DecisionEndpoint
		}
		if c.Models[i].DecisionUIName == "" {
			c.Models[i].DecisionUIName = c.DecisionModelUIName
		}
		if c.Models[i].DecisionModel == "" {
			return fmt.Errorf("models[%d].decisionModel is required", i)
		}
		if c.Models[i].ChallengerModel == "" {
			c.Models[i].ChallengerModel = c.Models[i].CommunicationModel
		}
		if c.Models[i].ChallengerModel == "" {
			return fmt.Errorf("models[%d].challengerModel is required", i)
		}
		if c.Models[i].AgentID == "" {
			c.Models[i].AgentID = string(rune('a' + i))
		}
	}
	if c.DecisionModel == "" {
		c.DecisionModel = c.Models[0].DecisionModel
	}
	if c.DecisionEndpoint == "" {
		c.DecisionEndpoint = c.Models[0].DecisionEndpoint
	}
	if c.DecisionModelUIName == "" {
		c.DecisionModelUIName = c.Models[0].DecisionUIName
	}
	if c.Simulation.Rounds == 0 {
		c.Simulation.Rounds = 100
	}
	if c.Simulation.Rounds < 1 || c.Simulation.Rounds > 10000 {
		return fmt.Errorf("simulation.rounds must be 1..10000")
	}
	if c.Simulation.ActionsPerRound == 0 {
		c.Simulation.ActionsPerRound = 1
	}
	if c.Simulation.ActionsPerRound != 1 {
		return fmt.Errorf("simulation.actions_per_round must be 1")
	}
	if c.Simulation.Mode == "" {
		c.Simulation.Mode = "parallel"
	}
	if c.Simulation.Mode != "parallel" {
		return fmt.Errorf("simulation.mode must be parallel")
	}
	if len(c.Variables) == 0 {
		return fmt.Errorf("variables are required")
	}
	if err := validateDerived(c); err != nil {
		return err
	}
	for id, v := range c.Variables {
		if id == "" || v.Type != "number" && v.Type != "integer" && v.Type != "boolean" {
			return fmt.Errorf("variable %q has invalid type", id)
		}
		if v.Type == "boolean" {
			continue
		}
		n, ok := number(v.Initial)
		if !ok || !finite(n) {
			return fmt.Errorf("variable %q initial must be finite number", id)
		}
		if v.Min != nil && v.Max != nil && *v.Min > *v.Max {
			return fmt.Errorf("variable %q has invalid bounds", id)
		}
		if v.Min != nil && n < *v.Min || v.Max != nil && n > *v.Max {
			return fmt.Errorf("variable %q initial is outside bounds", id)
		}
		if v.Type == "integer" && math.Trunc(n) != n {
			return fmt.Errorf("variable %q initial must be integer", id)
		}
	}
	seen := map[string]bool{}
	hasWait := false
	for _, a := range c.Actions {
		if a.ID == "" || seen[a.ID] {
			return fmt.Errorf("duplicate or empty action ID")
		}
		seen[a.ID] = true
		if a.ID == "wait" {
			hasWait = true
		}
		if a.When == "" {
			return fmt.Errorf("action %q requires when", a.ID)
		}
		if _, err := Compile(a.When); err != nil {
			return fmt.Errorf("action %q: %w", a.ID, err)
		}
		for _, e := range a.Effects {
			if err := validateEffect(e, c); err != nil {
				return fmt.Errorf("action %q: %w", a.ID, err)
			}
		}
	}
	if !hasWait {
		return fmt.Errorf("actions must include wait")
	}
	for _, r := range c.Rules {
		if r.ID == "" || r.Trigger == "" {
			return fmt.Errorf("rules require id and trigger")
		}
		switch r.Trigger {
		case "on_start", "on_round_start", "on_action", "on_round_end", "on_interval", "on_threshold", "on_end":
		default:
			return fmt.Errorf("rule %q has invalid trigger", r.ID)
		}
		if r.When != "" {
			if _, err := Compile(r.When); err != nil {
				return err
			}
		}
		for _, e := range r.Effects {
			if err := validateEffect(e, c); err != nil {
				return err
			}
		}
	}
	for _, e := range c.Events {
		if e.Round < 1 || e.Round > c.Simulation.Rounds {
			return fmt.Errorf("event round %d outside simulation", e.Round)
		}
		for _, x := range e.Effects {
			if err := validateEffect(x, c); err != nil {
				return err
			}
		}
	}
	for _, o := range c.Objectives {
		if o.ID == "" {
			return fmt.Errorf("objective ID required")
		}
		if _, err := Compile(o.Expression); err != nil {
			return err
		}
	}
	if c.Scoring.Expression == "" {
		return fmt.Errorf("scoring.expression is required")
	}
	if _, err := Compile(c.Scoring.Expression); err != nil {
		return fmt.Errorf("scoring: %w", err)
	}
	if c.Scoring.TieTolerance == 0 {
		c.Scoring.TieTolerance = 0.000001
	}
	if c.Scoring.SurvivalFirst && c.Scoring.SurvivalObjective == "" {
		return fmt.Errorf("scoring.survival_objective is required")
	}
	validTypes := map[string]bool{"container": true, "processor": true, "connection": true, "gauge": true, "progress_bar": true, "numeric_display": true, "status_indicator": true, "line_chart": true, "scoreboard": true, "event_log": true, "action_log": true, "leaderboard": true}
	seenVisual := map[string]bool{}
	for _, v := range c.Visualization.Components {
		if v.ID == "" || !validTypes[v.Type] {
			return fmt.Errorf("visual component %q has unsupported type", v.ID)
		}
		if seenVisual[v.ID] {
			return fmt.Errorf("duplicate visual component %q", v.ID)
		}
		seenVisual[v.ID] = true
		if v.Bind != "" && !c.hasValue(v.Bind) {
			return fmt.Errorf("visual component %q binds unknown value %q", v.ID, v.Bind)
		}
	}
	for _, v := range c.Visualization.Effects {
		if v.ID == "" || v.Style == "" || v.Target == "" {
			return fmt.Errorf("visual effects require id, target, and style")
		}
		if !seenVisual[v.Target] && v.Target != "scene" {
			return fmt.Errorf("visual effect %q targets unknown component %q", v.ID, v.Target)
		}
		if v.Bind != "" && !c.hasValue(v.Bind) {
			return fmt.Errorf("visual effect %q binds unknown value %q", v.ID, v.Bind)
		}
	}
	return nil
}
func validateDerived(c *Config) error {
	deps := map[string][]string{}
	for name, source := range c.Derived {
		ts, err := lex(source)
		if err != nil {
			return fmt.Errorf("derived %q: %w", name, err)
		}
		for i, t := range ts {
			if t.k != "id" || t.s == "true" || t.s == "false" {
				continue
			}
			if i+1 < len(ts) && ts[i+1].s == "(" {
				continue
			}
			if _, ok := c.Variables[t.s]; !ok {
				if _, ok := c.Derived[t.s]; !ok {
					return fmt.Errorf("derived %q references unknown value %q", name, t.s)
				}
				deps[name] = append(deps[name], t.s)
			}
		}
	}
	state := map[string]int{}
	var visit func(string) error
	visit = func(n string) error {
		if state[n] == 1 {
			return fmt.Errorf("cyclic derived dependency at %q", n)
		}
		if state[n] == 2 {
			return nil
		}
		state[n] = 1
		for _, d := range deps[n] {
			if err := visit(d); err != nil {
				return err
			}
		}
		state[n] = 2
		return nil
	}
	for n := range c.Derived {
		if err := visit(n); err != nil {
			return err
		}
	}
	return nil
}
func (c *Config) hasValue(k string) bool {
	if _, ok := c.Variables[k]; ok {
		return true
	}
	if _, ok := c.Derived[k]; ok {
		return true
	}
	return false
}
func validateEffect(e Effect, c *Config) error {
	switch e.Op {
	case "set", "increment", "decrement", "transfer", "enable", "disable", "terminate":
	default:
		return fmt.Errorf("unsupported effect %q", e.Op)
	}
	if e.Op != "terminate" && e.Target == "" {
		return fmt.Errorf("effect target required")
	}
	if e.Target != "" && e.Op != "transfer" && !c.hasValue(e.Target) {
		return fmt.Errorf("unknown effect target %q", e.Target)
	}
	if e.Op == "transfer" {
		parts := strings.Split(e.Target, "->")
		if len(parts) != 2 || !c.hasValue(strings.TrimSpace(parts[0])) || !c.hasValue(strings.TrimSpace(parts[1])) {
			return fmt.Errorf("transfer target must be source->destination variables")
		}
	}
	if e.Op == "transfer" && e.Value == "" {
		return fmt.Errorf("transfer requires value")
	}
	if e.Value != "" {
		if _, err := Compile(e.Value); err != nil {
			return err
		}
	}
	return nil
}
func number(v any) (float64, bool) {
	switch x := v.(type) {
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case uint64:
		return float64(x), true
	case float64:
		return x, true
	case float32:
		return float64(x), true
	}
	return 0, false
}
func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
func ResolveOutput(root, name string) (string, error) {
	p := filepath.Clean(filepath.Join(root, name))
	r := filepath.Clean(root)
	if p != r && !strings.HasPrefix(p, r+string(os.PathSeparator)) {
		return "", fmt.Errorf("output path escapes root")
	}
	return p, nil
}
