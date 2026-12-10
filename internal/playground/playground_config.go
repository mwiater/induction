package playground

import (
	"bytes"
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

type PlaygroundConfig struct {
	Version                    int                 `yaml:"version"`
	BackendConfig              string              `yaml:"backendConfig"`
	Challenge                  string              `yaml:"challenge"`
	Challenges                 []Challenge         `yaml:"challenges"`
	PercentCommunicationChance float64             `yaml:"percentCommunicationChance"`
	Server                     PlaygroundServer    `yaml:"server"`
	Models                     []ModelAssignment   `yaml:"models"`
	Inference                  PlaygroundInference `yaml:"inference"`
}
type PlaygroundServer struct {
	Host   string `yaml:"host"`
	Port   int    `yaml:"port"`
	NoOpen bool   `yaml:"noOpen"`
}
type ModelAssignment struct {
	AgentID               string `yaml:"agentId"`
	DecisionEndpoint      string `yaml:"decisionEndpoint"`
	DecisionModel         string `yaml:"decisionModel"`
	CommunicationModel    string `yaml:"communicationModel"`
	CommunicationEndpoint string `yaml:"communicationEndpoint"`
	DecisionUIName        string `yaml:"decisionUIName"`
	CommunicationUIName   string `yaml:"communicationUIName"`
}
type PlaygroundInference struct {
	TimeoutMs                int     `yaml:"timeoutMs"`
	CommunicationMaxTokens   int     `yaml:"communicationMaxTokens"`
	CommunicationTemperature float64 `yaml:"communicationTemperature"`
}

func LoadPlaygroundConfig(path string) (*PlaygroundConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("load playground config %q: %w", path, err)
	}
	var cfg PlaygroundConfig
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&cfg); err != nil {
		return nil, fmt.Errorf("parse playground config %q: %w", path, err)
	}
	if err := validatePlaygroundConfig(&cfg); err != nil {
		return nil, fmt.Errorf("validate playground config %q: %w", path, err)
	}
	return &cfg, nil
}
func validatePlaygroundConfig(c *PlaygroundConfig) error {
	if c.Version != 1 {
		return fmt.Errorf("version must be 1")
	}
	if c.Server.Host == "" {
		c.Server.Host = "0.0.0.0"
	}
	if c.Server.Host != "0.0.0.0" {
		return fmt.Errorf("server.host must be 0.0.0.0")
	}
	if c.Server.Port == 0 {
		c.Server.Port = 8090
	}
	if c.Server.Port < 1 || c.Server.Port > 65535 {
		return fmt.Errorf("server.port must be 1-65535")
	}
	if c.PercentCommunicationChance < 0 || c.PercentCommunicationChance > 1 {
		return fmt.Errorf("percentCommunicationChance must be between 0 and 1")
	}
	if c.BackendConfig == "" {
		c.BackendConfig = "induction.yaml"
	}
	if c.Challenge == "" {
		c.Challenge = "cooperative-switches"
	}
	if len(c.Models) != 2 {
		return fmt.Errorf("models must contain exactly two agent assignments")
	}
	challengeConfig := Config{Version: c.Version, DefaultChallenge: c.Challenge, Challenges: c.Challenges}
	if err := validateConfig(&challengeConfig); err != nil {
		return fmt.Errorf("challenges: %w", err)
	}
	c.Challenge = challengeConfig.DefaultChallenge
	seen := map[string]bool{}
	for _, m := range c.Models {
		if m.AgentID == "" || seen[m.AgentID] {
			return fmt.Errorf("model agent IDs must be unique and nonempty")
		}
		seen[m.AgentID] = true
		if m.DecisionModel == "" {
			return fmt.Errorf("decisionModel is required for agent %q", m.AgentID)
		}
		if m.CommunicationModel == "" {
			return fmt.Errorf("communicationModel is required for agent %q", m.AgentID)
		}
	}
	if c.Inference.TimeoutMs == 0 {
		c.Inference.TimeoutMs = 180000
	}
	if c.Inference.CommunicationMaxTokens == 0 {
		c.Inference.CommunicationMaxTokens = 128
	}
	return nil
}
