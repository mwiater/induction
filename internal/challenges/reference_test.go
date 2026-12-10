package challenges

import "testing"

func TestReferenceBenchmarkThirtySeeds(t *testing.T) {
	c, err := Load("../../challenges/induction-challenge-reactor.yaml")
	if err != nil {
		t.Fatal(err)
	}
	rows, err := ValidateReferenceSeparation(c)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("reference report: %+v", rows)
	if len(rows) != 4 || rows[0].Seeds != 30 {
		t.Fatalf("unexpected reference report: %#v", rows)
	}
}
