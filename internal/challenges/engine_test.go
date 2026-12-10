package challenges

import (
	"math"
	"testing"

	induction "github.com/mwiater/induction"
)

func TestExpression(t *testing.T) {
	for _, tc := range []struct {
		s    string
		want float64
	}{{"1 + 2 * 3", 7}, {"clamp(10, 0, 5)", 5}, {"if(true, 4, 1)", 4}} {
		v, err := Eval(tc.s, map[string]Value{})
		if err != nil || v.IsBool || v.Number != tc.want {
			t.Fatalf("%s: %#v %v", tc.s, v, err)
		}
	}
	v, err := Eval("false && (1 / 0 > 1)", nil)
	if err != nil || v.Bool {
		t.Fatalf("short circuit: %#v %v", v, err)
	}
}

func TestMatchActionAcceptsOrdinalAndID(t *testing.T) {
	actions := []Action{{ID: "rate_up", Label: "Increase rate"}, {ID: "wait", Label: "Maintain settings"}}
	if got := matchAction("1", actions); got != "rate_up" {
		t.Fatalf("ordinal = %q", got)
	}
	if got := matchAction("wait", actions); got != "wait" {
		t.Fatalf("id = %q", got)
	}
	if got := matchAction("9", actions); got != "" {
		t.Fatalf("out-of-range = %q", got)
	}
	if got := matchAction("2. wait", actions); got != "wait" {
		t.Fatalf("numbered ID = %q", got)
	}
}

func TestInteractionTextFallsBackToReasoningContent(t *testing.T) {
	got := interactionText(induction.Interaction{Content: "", ReasoningContent: "upgrade"})
	if got != "upgrade" {
		t.Fatalf("reasoning fallback = %q, want upgrade", got)
	}
	got = interactionText(induction.Interaction{Content: "wait", ReasoningContent: "upgrade"})
	if got != "wait" {
		t.Fatalf("visible content = %q, want wait", got)
	}
}

func TestActionGrammarUsesOnlyLegalIDs(t *testing.T) {
	got := ActionGrammar([]Action{{ID: "rate_up"}, {ID: "buy_ore"}})
	want := "root ::= \"rate_up\" | \"buy_ore\"\n"
	if got != want {
		t.Fatalf("grammar = %q, want %q", got, want)
	}
}
func TestReactorLoadsAndFirstWait(t *testing.T) {
	c, err := Load("../../challenges/induction-challenge-reactor.yaml")
	if err != nil {
		t.Fatal(err)
	}
	e, err := New(c)
	if err != nil {
		t.Fatal(err)
	}
	tr, err := e.Step(e.Initial(), "wait")
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]float64{"ore": 99, "fuel": 98, "coolant": 98, "product": 2, "temperature": 36.5, "pressure": 22, "integrity": 100} {
		if got := tr.After.Values[id].Number; got != want {
			t.Fatalf("%s = %v, want %v", id, got, want)
		}
	}
	score, err := e.Score(tr.After)
	if err != nil || score != 8 {
		t.Fatalf("score = %v, err=%v", score, err)
	}
	if math.IsNaN(score) {
		t.Fatal("NaN")
	}
}

func TestAtomicTransferRollbackAndScheduledPreparation(t *testing.T) {
	min, max := 0.0, 100.0
	c := &Config{Version: 1, Metadata: Metadata{ID: "fixture"}, Models: []ModelSpec{{DecisionModel: "d", ChallengerModel: "a"}, {DecisionModel: "d", ChallengerModel: "b"}}, Simulation: Simulation{Rounds: 2, ActionsPerRound: 1}, Variables: map[string]Variable{"a": {Type: "number", Initial: 10, Min: &min, Max: &max}, "b": {Type: "number", Initial: 0, Min: &min, Max: &max}, "flag": {Type: "boolean", Initial: false}}, Actions: []Action{{ID: "wait", When: "true"}, {ID: "bad", When: "true", Effects: []Effect{{Op: "transfer", Target: "a->b", Value: "20"}}}}, Events: []Event{{Round: 1, Effects: []Effect{{Op: "enable", Target: "flag"}}}}, Scoring: Scoring{Expression: "a + b"}, Termination: []Termination{}}
	e, err := New(c)
	if err != nil {
		t.Fatal(err)
	}
	s, err := e.Prepare(e.Initial())
	if err != nil {
		t.Fatal(err)
	}
	if !s.Values["flag"].Bool {
		t.Fatal("scheduled event was not prepared")
	}
	before := s.Clone()
	if _, err := e.Step(s, "bad"); err == nil {
		t.Fatal("oversized transfer should fail")
	}
	if before.Values["a"].Number != s.Values["a"].Number || before.Values["b"].Number != s.Values["b"].Number {
		t.Fatal("failed atomic effect changed state")
	}
}
