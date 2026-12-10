package playground

import (
	"bytes"
	"fmt"
	"gopkg.in/yaml.v3"
	"os"
	"regexp"
)

const maxConfigBytes = 1 << 20

var hexColor = regexp.MustCompile("^#[0-9a-fA-F]{6}$")

type Config struct {
	Version          int         `yaml:"version"`
	DefaultChallenge string      `yaml:"defaultChallenge"`
	Challenges       []Challenge `yaml:"challenges"`
}
type Challenge struct {
	ID                 string         `yaml:"id"`
	Name               string         `yaml:"name"`
	Description        string         `yaml:"description"`
	World              World          `yaml:"world"`
	Agents             []Agent        `yaml:"agents"`
	Objects            []Object       `yaml:"objects"`
	Actions            []string       `yaml:"actions"`
	Simulation         Simulation     `yaml:"simulation"`
	Inference          Inference      `yaml:"inference"`
	Observation        Observation    `yaml:"observation"`
	Communication      Communication  `yaml:"communication"`
	Events             []Event        `yaml:"events"`
	Objectives         Objectives     `yaml:"objectives"`
	Scoring            Scoring        `yaml:"scoring"`
	Mechanics          map[string]any `yaml:"mechanics"`
	VisibilityRadius   int            `yaml:"visibilityRadius"`
	CommunicationRange int            `yaml:"communicationRange"`
}
type World struct {
	Columns    int    `yaml:"columns"`
	Rows       int    `yaml:"rows"`
	CellSize   int    `yaml:"cellSize"`
	Background string `yaml:"background"`
	GridColor  string `yaml:"gridColor"`
}
type Point struct {
	X int `yaml:"x"`
	Y int `yaml:"y"`
}
type Agent struct {
	ID                 string   `yaml:"id"`
	Name               string   `yaml:"name"`
	Personality        string   `yaml:"personality"`
	DecisionModel      string   `yaml:"decisionModel"`
	CommunicationModel string   `yaml:"communicationModel"`
	Color              string   `yaml:"color"`
	Position           Point    `yaml:"position"`
	SystemPrompt       string   `yaml:"systemPrompt"`
	Abilities          []string `yaml:"abilities"`
	InitialEnergy      int      `yaml:"initialEnergy"`
	MaxEnergy          int      `yaml:"maxEnergy"`
}
type Object struct {
	ID       string         `yaml:"id"`
	Type     string         `yaml:"type"`
	X        int            `yaml:"x"`
	Y        int            `yaml:"y"`
	Width    int            `yaml:"width"`
	Height   int            `yaml:"height"`
	Label    string         `yaml:"label"`
	State    string         `yaml:"state"`
	Receiver string         `yaml:"receiver"`
	Params   map[string]any `yaml:"params"`
}
type Simulation struct {
	MaxTurns            int    `yaml:"maxTurns"`
	TurnOrder           string `yaml:"turnOrder"`
	TurnDelayMs         int    `yaml:"turnDelayMs"`
	InvalidAction       string `yaml:"invalidAction"`
	AgentsBlockMovement bool   `yaml:"agentsBlockMovement"`
}
type Inference struct {
	CommunicationMaxTokens   int     `yaml:"communicationMaxTokens"`
	CommunicationTemperature float64 `yaml:"communicationTemperature"`
	TimeoutMs                int     `yaml:"timeoutMs"`
	HistoryTurns             int     `yaml:"historyTurns"`
}
type Observation struct {
	Screenshot         bool `yaml:"screenshot"`
	IncludeCoordinates bool `yaml:"includeCoordinates"`
	IncludeObjects     bool `yaml:"includeObjects"`
	IncludeHistory     bool `yaml:"includeHistory"`
}
type Communication struct {
	Enabled          bool `yaml:"enabled"`
	MaxMessageLength int  `yaml:"maxMessageLength"`
	HistoryLimit     int  `yaml:"historyLimit"`
	BubbleDurationMs int  `yaml:"bubbleDurationMs"`
}
type Event struct {
	ID   string    `yaml:"id"`
	Once bool      `yaml:"once"`
	When Predicate `yaml:"when"`
	Then []Effect  `yaml:"then"`
}
type Predicate struct {
	All      []Predicate `yaml:"all,omitempty"`
	Any      []Predicate `yaml:"any,omitempty"`
	Not      *Predicate  `yaml:"not,omitempty"`
	Object   string      `yaml:"object,omitempty"`
	Agent    string      `yaml:"agent,omitempty"`
	State    string      `yaml:"state,omitempty"`
	Inside   string      `yaml:"inside,omitempty"`
	Metric   string      `yaml:"metric,omitempty"`
	Operator string      `yaml:"operator,omitempty"`
	Value    float64     `yaml:"value,omitempty"`
}
type Effect struct {
	Action string `yaml:"action"`
	Target string `yaml:"target"`
	Value  string `yaml:"value"`
}
type Objectives struct {
	Success Predicate `yaml:"success"`
	Failure Predicate `yaml:"failure"`
}
type Scoring struct {
	Initial          int `yaml:"initial"`
	PerTurn          int `yaml:"perTurn"`
	PerCollision     int `yaml:"perCollision"`
	PerInvalidAction int `yaml:"perInvalidAction"`
	PerMessage       int `yaml:"perMessage"`
	OnSuccess        int `yaml:"onSuccess"`
}

func DefaultConfig() (*Config, error) { return ParseConfig([]byte(defaultYAML)) }
func LoadConfig(path string) (*Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseConfig(b)
}
func ParseConfig(data []byte) (*Config, error) {
	if len(data) == 0 || len(data) > maxConfigBytes {
		return nil, fmt.Errorf("challenge configuration must be between 1 byte and 1 MiB")
	}
	var root yaml.Node
	dec := yaml.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(&root); err != nil {
		return nil, fmt.Errorf("decode challenge YAML: %w", err)
	}
	var extra yaml.Node
	if err := dec.Decode(&extra); err == nil && extra.Kind != 0 {
		return nil, fmt.Errorf("multiple YAML documents are not supported")
	}
	if err := checkDuplicateKeys(&root); err != nil {
		return nil, err
	}
	var c Config
	dec2 := yaml.NewDecoder(bytes.NewReader(data))
	dec2.KnownFields(true)
	if err := dec2.Decode(&c); err != nil {
		return nil, fmt.Errorf("challenge YAML fields: %w", err)
	}
	if err := validateConfig(&c); err != nil {
		return nil, err
	}
	return &c, nil
}
func checkDuplicateKeys(n *yaml.Node) error {
	if n == nil {
		return nil
	}
	if n.Kind == yaml.MappingNode {
		seen := map[string]bool{}
		for i := 0; i < len(n.Content); i += 2 {
			k := n.Content[i]
			if seen[k.Value] {
				return fmt.Errorf("duplicate YAML key %q", k.Value)
			}
			seen[k.Value] = true
		}
	}
	for _, x := range n.Content {
		if err := checkDuplicateKeys(x); err != nil {
			return err
		}
	}
	return nil
}
func validateConfig(c *Config) error {
	if c.Version != 1 {
		return fmt.Errorf("unsupported challenge config version %d", c.Version)
	}
	if len(c.Challenges) == 0 || len(c.Challenges) > 50 {
		return fmt.Errorf("challenges must contain 1-50 entries")
	}
	ids := map[string]bool{}
	found := false
	for _, ch := range c.Challenges {
		if ch.ID == "" || ids[ch.ID] {
			return fmt.Errorf("duplicate or missing challenge id %q", ch.ID)
		}
		ids[ch.ID] = true
		if ch.ID == c.DefaultChallenge {
			found = true
		}
		if err := validateChallenge(ch); err != nil {
			return fmt.Errorf("challenge %q: %w", ch.ID, err)
		}
	}
	if c.DefaultChallenge == "" {
		c.DefaultChallenge = c.Challenges[0].ID
	} else if !found {
		return fmt.Errorf("defaultChallenge %q not found", c.DefaultChallenge)
	}
	return nil
}
func validateChallenge(c Challenge) error {
	if c.World.Columns < 4 || c.World.Columns > 32 || c.World.Rows < 4 || c.World.Rows > 32 || c.World.CellSize < 24 || c.World.CellSize > 96 || c.World.Columns*c.World.CellSize > 2048 || c.World.Rows*c.World.CellSize > 2048 {
		return fmt.Errorf("invalid world dimensions")
	}
	if !hexColor.MatchString(c.World.Background) || !hexColor.MatchString(c.World.GridColor) {
		return fmt.Errorf("world colors must be six-digit hex")
	}
	if len(c.Agents) != 2 {
		return fmt.Errorf("exactly two agents are required")
	}
	if c.Simulation.MaxTurns < 1 || c.Simulation.MaxTurns > 1000 {
		return fmt.Errorf("maxTurns must be 1-1000")
	}
	if c.Inference.TimeoutMs < 1000 || c.Inference.TimeoutMs > 600000 {
		return fmt.Errorf("timeoutMs must be 1000-600000")
	}
	if c.Communication.MaxMessageLength < 1 || c.Communication.MaxMessageLength > 500 {
		return fmt.Errorf("maxMessageLength must be 1-500")
	}
	if !c.Observation.Screenshot {
		return fmt.Errorf("observation.screenshot must be true")
	}
	ids := map[string]bool{}
	for _, a := range c.Agents {
		if a.ID == "" || ids[a.ID] {
			return fmt.Errorf("duplicate or missing agent id")
		}
		ids[a.ID] = true
		if !hexColor.MatchString(a.Color) || !inside(c.World, a.Position.X, a.Position.Y) {
			return fmt.Errorf("invalid agent %q", a.ID)
		}
	}
	for _, o := range c.Objects {
		if o.ID == "" || ids[o.ID] {
			return fmt.Errorf("duplicate or missing object id %q", o.ID)
		}
		ids[o.ID] = true
		w, h := o.Width, o.Height
		if w == 0 {
			w = 1
		}
		if h == 0 {
			h = 1
		}
		if w < 1 || h < 1 || o.X < 0 || o.Y < 0 || o.X+w > c.World.Columns || o.Y+h > c.World.Rows {
			return fmt.Errorf("object %q is out of bounds", o.ID)
		}
		if o.Type != "wall" && o.Type != "pressure-plate" && o.Type != "door" && o.Type != "goal-zone" && o.Type != "package" && o.Type != "delivery-zone" && o.Type != "key" && o.Type != "lock" && o.Type != "switch" && o.Type != "crate" && o.Type != "conveyor" && o.Type != "ice" && o.Type != "recharge" && o.Type != "hazard" && o.Type != "ability-station" {
			return fmt.Errorf("object %q has unsupported type", o.ID)
		}
		if o.Type == "package" && o.Receiver == "" {
			return fmt.Errorf("package %q requires a receiver", o.ID)
		}
		if o.Type == "door" && (o.State != "open" && o.State != "closed") {
			return fmt.Errorf("door %q requires open/closed state", o.ID)
		}
	}
	return nil
}
func inside(w World, x, y int) bool { return x >= 0 && y >= 0 && x < w.Columns && y < w.Rows }

const defaultYAML = "version: 1\n" +
	"defaultChallenge: cooperative-switches\n" +
	"challenges:\n" +
	"  - id: cooperative-switches\n" +
	"    name: Cooperative Switches\n" +
	"    description: Both agents must activate separate plates and reach the exit.\n" +
	"    world: {columns: 12, rows: 8, cellSize: 64, background: '#17212e', gridColor: '#344254'}\n" +
	"    agents:\n" +
	"      - {id: a, name: Atlas, decisionModel: auto, communicationModel: auto, color: '#60a5fa', position: {x: 1, y: 1}, systemPrompt: Cooperate with the other agent.}\n" +
	"      - {id: b, name: Nova, decisionModel: auto, communicationModel: auto, color: '#fbbf24', position: {x: 1, y: 6}, systemPrompt: Cooperate with the other agent.}\n" +
	"    objects:\n" +
	"      - {id: plate-a, type: pressure-plate, x: 3, y: 1, label: P1}\n" +
	"      - {id: plate-b, type: pressure-plate, x: 3, y: 6, label: P2}\n" +
	"      - {id: wall-top, type: wall, x: 6, y: 0, width: 1, height: 3}\n" +
	"      - {id: gate, type: door, x: 6, y: 3, state: closed, label: Gate}\n" +
	"      - {id: wall-bottom, type: wall, x: 6, y: 4, width: 1, height: 4}\n" +
	"      - {id: exit, type: goal-zone, x: 9, y: 3, width: 2, height: 2, label: Exit}\n" +
	"    actions: [up, down, left, right, wait]\n" +
	"    simulation: {maxTurns: 80, turnOrder: round-robin, turnDelayMs: 350, invalidAction: consume-turn, agentsBlockMovement: true}\n" +
	"    inference: {communicationMaxTokens: 128, communicationTemperature: 0.2, timeoutMs: 180000, historyTurns: 6}\n" +
	"    observation: {screenshot: true, includeCoordinates: true, includeObjects: true, includeHistory: true}\n" +
	"    communication: {enabled: true, maxMessageLength: 160, historyLimit: 8, bubbleDurationMs: 4000}\n" +
	"    events:\n" +
	"      - id: open-gate\n" +
	"        once: true\n" +
	"        when: {all: [{object: plate-a, state: active}, {object: plate-b, state: active}]}\n" +
	"        then: [{action: set-state, target: gate, value: open}]\n" +
	"    objectives:\n" +
	"      success: {all: [{object: gate, state: open}, {agent: a, inside: exit}, {agent: b, inside: exit}]}\n" +
	"      failure: {metric: turns, operator: gte, value: 80}\n" +
	"    scoring: {initial: 1000, perTurn: -5, perCollision: -10, perInvalidAction: -20, perMessage: -1, onSuccess: 500}\n"
