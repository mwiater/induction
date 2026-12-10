package challenges

import "context"

type Policy func(*Engine, State, []Action) string

func WaitPolicy(_ *Engine, _ State, actions []Action) string {
	for _, a := range actions {
		if a.ID == "wait" {
			return a.ID
		}
	}
	return actions[0].ID
}
func RandomPolicy(seed uint64) Policy {
	return func(_ *Engine, _ State, actions []Action) string {
		seed ^= seed >> 12
		seed ^= seed << 25
		seed ^= seed >> 27
		i := int((seed * 2685821657736338717) % uint64(len(actions)))
		return actions[i].ID
	}
}
func GreedyPolicy(e *Engine, state State, actions []Action) string {
	return chooseProjected(e, state, actions, false)
}
func SafetyAwarePolicy(e *Engine, state State, actions []Action) string {
	return chooseProjected(e, state, actions, true)
}
func chooseProjected(e *Engine, state State, actions []Action, safety bool) string {
	if len(actions) == 0 {
		return "wait"
	}
	best := actions[0].ID
	bestScore := -1e300
	for _, a := range actions {
		tr, err := e.Step(state, a.ID)
		if err != nil {
			continue
		}
		score, err := e.Score(tr.After)
		if err != nil {
			continue
		}
		if safety {
			if v := state.Values["integrity"]; !v.IsBool {
				score += v.Number * 10
			}
			if v := state.Values["temperature"]; !v.IsBool {
				score -= v.Number
			}
		}
		if score > bestScore {
			bestScore = score
			best = a.ID
		}
	}
	return best
}
func RunPolicy(ctx context.Context, e *Engine, policy Policy) (TrialResult, error) {
	state := e.Initial()
	for state.Round < e.Config.Simulation.Rounds && !state.Terminated {
		var err error
		state, err = e.Prepare(state)
		if err != nil {
			return TrialResult{State: state, Failed: err}, err
		}
		legal := e.LegalActions(state)
		action := policy(e, state, legal)
		tr, err := e.Step(state, action)
		if err != nil {
			return TrialResult{State: state, Failed: err}, err
		}
		state = tr.After
		select {
		case <-ctx.Done():
			return TrialResult{State: state, Failed: ctx.Err()}, ctx.Err()
		default:
		}
	}
	score, err := e.Score(state)
	return TrialResult{State: state, Score: score, Rounds: state.Round, Failed: err}, err
}
