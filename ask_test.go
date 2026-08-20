package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestEnvStripsQuotes(t *testing.T) {
	t.Setenv("AI_PROVIDER", `"ollama"`)
	if got := env("AI_PROVIDER", ""); got != "ollama" {
		t.Fatalf("got %q", got)
	}
}

func TestResolveNumericUser(t *testing.T) {
	if got := resolveSleeperUserID(newSleeperClient(), "739209772242522112"); got != "739209772242522112" {
		t.Fatalf("got %q", got)
	}
}

func TestAskWithoutOverlaySkipsLLM(t *testing.T) {
	called := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		time.Sleep(time.Second)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	t.Setenv("OLLAMA_URL", srv.URL+"/api/generate")
	st := newStore(nil, defaultYouUserID, t.TempDir()+"/manual.json")
	start := time.Now()
	got := st.askAI("", false)
	if time.Since(start) > 200*time.Millisecond {
		t.Fatal("formula ask waited on llm")
	}
	if called {
		t.Fatal("formula ask hit ollama")
	}
	if got.Suggestions == nil || got.Needs == nil {
		t.Fatal("nil slices")
	}
	if _, err := json.Marshal(got); err != nil {
		t.Fatal(err)
	}
}

func TestOllamaThinkDefaultFalse(t *testing.T) {
	t.Setenv("OLLAMA_THINK", "")
	if ollamaThink() {
		t.Fatal("think should default false")
	}
	t.Setenv("OLLAMA_THINK", `"false"`)
	if ollamaThink() {
		t.Fatal("quoted false should be false")
	}
}
