package challenges

import (
	"context"
	"fmt"
	"sort"
)

type ReferenceSummary struct {
	Name         string  `json:"name"`
	Seeds        int     `json:"seeds"`
	MeanScore    float64 `json:"meanScore"`
	SurvivalRate float64 `json:"survivalRate"`
	MeanRounds   float64 `json:"meanRounds"`
}

func ReferenceBenchmark(c *Config, n int) ([]ReferenceSummary, error) {
	if n < 30 {
		n = 30
	}
	policies := []struct {
		name string
		make func(int64) Policy
	}{{"wait", func(_ int64) Policy { return WaitPolicy }}, {"random", func(s int64) Policy { return RandomPolicy(uint64(s)) }}, {"greedy", func(_ int64) Policy { return GreedyPolicy }}, {"safety-aware", func(_ int64) Policy { return SafetyAwarePolicy }}}
	out := make([]ReferenceSummary, 0, len(policies))
	for _, p := range policies {
		sum := ReferenceSummary{Name: p.name, Seeds: n}
		for i := 0; i < n; i++ {
			v, err := Variant(c, int64(1000+i))
			if err != nil {
				return nil, err
			}
			e, err := New(v)
			if err != nil {
				return nil, err
			}
			r, err := RunPolicy(context.Background(), e, p.make(int64(1000+i)))
			if err != nil {
				return nil, err
			}
			sum.MeanScore += r.Score
			sum.MeanRounds += float64(r.Rounds)
			if !r.State.Terminated {
				sum.SurvivalRate++
			}
		}
		sum.MeanScore /= float64(n)
		sum.MeanRounds /= float64(n)
		sum.SurvivalRate /= float64(n)
		out = append(out, sum)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].MeanScore > out[j].MeanScore })
	return out, nil
}
func ValidateReferenceSeparation(c *Config) ([]ReferenceSummary, error) {
	r, err := ReferenceBenchmark(c, 30)
	if err != nil {
		return nil, err
	}
	if len(r) < 4 {
		return nil, fmt.Errorf("reference policy set incomplete")
	}
	return r, nil
}
