package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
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
	st := newStore(nil, defaultYouUserID, t.TempDir()+"/manual.json", t.TempDir()+"/settings.json", nil, "")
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

func TestOllamaTimeoutBounds(t *testing.T) {
	t.Setenv("OLLAMA_TIMEOUT", "")
	if got := ollamaTimeout(); got != 90*time.Second {
		t.Fatalf("default %v", got)
	}
	t.Setenv("OLLAMA_TIMEOUT", "400")
	if got := ollamaTimeout(); got != 300*time.Second {
		t.Fatalf("cap %v", got)
	}
	t.Setenv("OLLAMA_TIMEOUT", "2")
	if got := ollamaTimeout(); got != 10*time.Second {
		t.Fatalf("min %v", got)
	}
}

func TestReadOllamaStream(t *testing.T) {
	raw := "{\"response\":\"{\\\"score\\\":80.5\",\"done\":false}\n{\"response\":\",\\\"reason\\\":\\\"ok\\\"}\",\"done\":true}\n"
	got, err := readOllamaStream(strings.NewReader(raw), "test", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	want := `{"score":80.5,"reason":"ok"}`
	if got != want {
		t.Fatalf("got %q", got)
	}
}

func TestCompleteOllamaStreams(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(50 * time.Millisecond)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("{\"response\":\"hello \",\"done\":false}\n{\"response\":\"world\",\"done\":true}\n"))
	}))
	defer srv.Close()
	t.Setenv("OLLAMA_TIMEOUT", "5")
	got, err := completeOllama(srv.URL+"/api/generate", "test", "hi", llmOpts{Predict: 8, Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if got != "hello world" {
		t.Fatalf("got %q", got)
	}
}

func TestOverlayWorkersSerializeOllama(t *testing.T) {
	t.Setenv("AI_PROVIDER", "ollama")
	t.Setenv("OPENAI_API_KEY", "")
	if got := overlayWorkers(); got != 1 {
		t.Fatalf("ollama workers %d", got)
	}
}
