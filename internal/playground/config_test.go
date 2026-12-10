package playground

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLoadPlaygroundConfig(t *testing.T) {
	c, err := LoadPlaygroundConfig("../../playgrounds/induction-playground-01.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if c.Server.Host != "0.0.0.0" || c.Server.Port != 8090 || c.PercentCommunicationChance < 0 || c.PercentCommunicationChance > 1 || len(c.Models) != 2 {
		t.Fatalf("unexpected playground config: %#v", c)
	}
	if c.Challenge != "cooperative-switches" || len(c.Challenges) != 1 {
		t.Fatalf("challenge config was not loaded: %#v", c)
	}
}

func TestLoadCreativePlaygroundConfig(t *testing.T) {
	c, err := LoadPlaygroundConfig("../../playgrounds/induction-playground-02.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if c.Server.Host != "0.0.0.0" || c.Challenge != "aurora-relay" || len(c.Challenges) != 1 || len(c.Models) != 2 {
		t.Fatalf("unexpected creative playground config: %#v", c)
	}
}

func TestLoadPackageHandoffPlaygroundConfig(t *testing.T) {
	c, err := LoadPlaygroundConfig("../../playgrounds/induction-playground-03.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if c.Server.Host != "0.0.0.0" || c.Challenge != "package-handoff" || len(c.Challenges) != 1 || len(c.Models) != 2 {
		t.Fatalf("unexpected package handoff playground config: %#v", c)
	}
}

func TestLoadMechanicsPlaygroundConfigs(t *testing.T) {
	for _, path := range []string{"../../playgrounds/induction-playground-04.yaml", "../../playgrounds/induction-playground-05.yaml"} {
		if _, err := LoadPlaygroundConfig(path); err != nil {
			t.Fatalf("load %s: %v", path, err)
		}
	}
}

func TestDefaultConfigAndStrictValidation(t *testing.T) {
	c, err := DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	if c.DefaultChallenge != "cooperative-switches" || len(c.Challenges) != 1 {
		t.Fatalf("unexpected default: %#v", c)
	}
	bad := strings.Replace(defaultYAML, "version: 1", "version: 2", 1)
	if _, err := ParseConfig([]byte(bad)); err == nil {
		t.Fatal("unsupported version accepted")
	}
	dup := "version: 1\nversion: 1\n"
	if _, err := ParseConfig([]byte(dup)); err == nil {
		t.Fatal("duplicate key accepted")
	}
}

func TestHealthAndToken(t *testing.T) {
	c, err := DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewServer(ServerOptions{Config: c})
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("GET", "/api/v1/health", nil)
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"status":"ok"`) {
		t.Fatalf("health: %d %s", w.Code, w.Body.String())
	}
	post := httptest.NewRequest("POST", "/api/v1/inference", strings.NewReader(`{}`))
	post.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	s.Handler().ServeHTTP(w, post)
	if w.Code != 403 {
		t.Fatalf("missing token: %d", w.Code)
	}
	page := httptest.NewRecorder()
	s.Handler().ServeHTTP(page, httptest.NewRequest("GET", "/", nil))
	if page.Code != 200 || !strings.Contains(page.Body.String(), "Start challenge") || !strings.Contains(page.Body.String(), "event-log") {
		t.Fatalf("playground page missing start/log UI: %d", page.Code)
	}
}
