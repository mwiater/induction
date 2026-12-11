package cli

import "testing"

func TestSelectRunAllModels(t *testing.T) {
	catalog := map[string]runAllModel{
		"generation": {id: "generation"},
		"vision":     {id: "vision", vision: true},
		"decision":   {id: "decision", decision: true},
	}

	models, err := selectRunAllModels(nil, true, catalog, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(models) != 2 || models[0].id != "generation" || models[1].id != "vision" {
		t.Fatalf("generation models = %#v", models)
	}

	models, err = selectRunAllModels([]string{"decision"}, false, catalog, false)
	if err != nil || len(models) != 1 || models[0].id != "decision" {
		t.Fatalf("decision model selection = %#v, err = %v", models, err)
	}

	models, err = selectRunAllModels([]string{"decision"}, false, catalog, true)
	if err != nil || len(models) != 1 || models[0].id != "decision" {
		t.Fatalf("decision models = %#v, err = %v", models, err)
	}
}

func TestCatalogModelsReturnsNoDecisionModelsWithoutError(t *testing.T) {
	catalog := map[string]runAllModel{
		"generation": {id: "generation"},
	}
	if models := catalogModels(catalog, true); len(models) != 0 {
		t.Fatalf("decision models = %#v, want none", models)
	}
}
