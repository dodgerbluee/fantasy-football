package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	defaultOllamaURL   = "http://192.168.69.7:11434/api/generate"
	defaultOllamaModel = "gemma4:26b"
	defaultOpenAIURL   = "https://api.openai.com/v1"
	defaultOpenAIModel = "gpt-5.6-terra"
)

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model               string          `json:"model"`
	Messages            []chatMessage   `json:"messages"`
	Temperature         *float64        `json:"temperature,omitempty"`
	MaxCompletionTokens int             `json:"max_completion_tokens,omitempty"`
	ResponseFormat      *responseFormat `json:"response_format,omitempty"`
	ReasoningEffort     string          `json:"reasoning_effort,omitempty"`
}

type responseFormat struct {
	Type string `json:"type"`
}

type chatResponse struct {
	Choices []struct {
		Message      chatMessage `json:"message"`
		FinishReason string      `json:"finish_reason"`
	} `json:"choices"`
}

type ollamaGenerateRequest struct {
	Model   string         `json:"model"`
	Prompt  string         `json:"prompt"`
	Stream  bool           `json:"stream"`
	Think   *bool          `json:"think,omitempty"`
	Format  any            `json:"format,omitempty"`
	Stop    []string       `json:"stop,omitempty"`
	Options map[string]any `json:"options,omitempty"`
}

type llmOpts struct {
	Format  any
	Predict int
	Stop    []string
	Timeout time.Duration
	Label   string
}

type ollamaGenerateResponse struct {
	Response string `json:"response"`
	Done     bool   `json:"done"`
	Error    string `json:"error,omitempty"`
}

func useOpenAI() bool {
	return strings.EqualFold(env("AI_PROVIDER", "ollama"), "openai") && openaiKey() != ""
}

func aiModel() string {
	if useOpenAI() {
		return env("OPENAI_MODEL", env("AI_MODEL", defaultOpenAIModel))
	}
	return env("OLLAMA_MODEL", env("AI_MODEL", defaultOllamaModel))
}

func openaiKey() string {
	return firstEnv("OPENAI_API_KEY", "AI_API_KEY")
}

func llmSource() (string, string) {
	if useOpenAI() {
		return "openai", aiModel()
	}
	return "ollama", aiModel()
}

func completeLLM(prompt string) (string, error) {
	return completeLLMOpts(prompt, llmOpts{Format: "json", Predict: 400})
}

func completeLLMOpts(prompt string, opts llmOpts) (string, error) {
	if useOpenAI() {
		base := env("OPENAI_BASE_URL", env("AI_BASE_URL", defaultOpenAIURL))
		return completeChat(base, openaiKey(), aiModel(), prompt, opts)
	}
	return completeOllama(env("OLLAMA_URL", defaultOllamaURL), aiModel(), prompt, opts)
}

func ollamaTimeout() time.Duration {
	sec := 90
	if v := env("OLLAMA_TIMEOUT", "90"); v != "" {
		fmt.Sscanf(v, "%d", &sec)
	}
	if sec < 10 {
		sec = 10
	}
	if sec > 300 {
		sec = 300
	}
	return time.Duration(sec) * time.Second
}

func overlayWorkers() int {
	if useOpenAI() {
		return 2
	}
	return 1
}

func ollamaThink() bool {
	v := strings.ToLower(env("OLLAMA_THINK", "false"))
	return v == "1" || v == "true" || v == "yes"
}

func completeOllama(rawURL, model, prompt string, opts llmOpts) (string, error) {
	endpoint := rawURL
	if !strings.Contains(endpoint, "/api/") {
		endpoint = strings.TrimRight(endpoint, "/") + "/api/generate"
	}
	predict := opts.Predict
	if predict <= 0 {
		predict = 400
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = ollamaTimeout()
	}
	label := strings.TrimSpace(opts.Label)
	if label == "" {
		label = model
	}
	think := ollamaThink()
	body, _ := json.Marshal(ollamaGenerateRequest{
		Model:  model,
		Prompt: prompt,
		Stream: true,
		Think:  &think,
		Format: opts.Format,
		Stop:   opts.Stop,
		Options: map[string]any{
			"temperature":    0.15,
			"repeat_penalty": 1.28,
			"num_predict":    predict,
		},
	})
	started := time.Now()
	log.Printf("ollama start %s model=%s timeout=%s prompt=%dB", label, model, timeout, len(prompt))
	stopWait := logWhileWaiting(label, timeout)
	defer stopWait()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			DialContext:           (&net.Dialer{Timeout: 2 * time.Second}).DialContext,
			ResponseHeaderTimeout: timeout,
			IdleConnTimeout:       30 * time.Second,
		},
	}
	res, err := client.Do(req)
	if err != nil {
		log.Printf("ollama fail %s after %s: %v", label, time.Since(started).Truncate(time.Millisecond), err)
		return "", err
	}
	defer res.Body.Close()
	log.Printf("ollama headers %s status=%s after %s", label, res.Status, time.Since(started).Truncate(time.Millisecond))
	if res.StatusCode >= 300 {
		raw, _ := io.ReadAll(res.Body)
		return "", fmt.Errorf("ollama %s: %s", res.Status, truncate(string(raw), 200))
	}
	text, err := readOllamaStream(res.Body, label, started)
	if err != nil {
		log.Printf("ollama fail %s after %s: %v", label, time.Since(started).Truncate(time.Millisecond), err)
		return "", err
	}
	log.Printf("ollama done %s after %s bytes=%d", label, time.Since(started).Truncate(time.Millisecond), len(text))
	return text, nil
}

func logWhileWaiting(label string, timeout time.Duration) func() {
	done := make(chan struct{})
	start := time.Now()
	go func() {
		t := time.NewTicker(5 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				elapsed := time.Since(start).Truncate(time.Second)
				remain := timeout - elapsed
				if remain < 0 {
					remain = 0
				}
				log.Printf("ollama waiting %s elapsed=%s remain=%s", label, elapsed, remain)
			}
		}
	}()
	var once sync.Once
	return func() { once.Do(func() { close(done) }) }
}

func readOllamaStream(r io.Reader, label string, started time.Time) (string, error) {
	dec := json.NewDecoder(r)
	var out strings.Builder
	first := true
	for {
		var chunk ollamaGenerateResponse
		if err := dec.Decode(&chunk); err != nil {
			if err == io.EOF {
				break
			}
			return "", err
		}
		if chunk.Error != "" {
			return "", fmt.Errorf("ollama: %s", chunk.Error)
		}
		if chunk.Response != "" {
			if first {
				log.Printf("ollama first token %s after %s", label, time.Since(started).Truncate(time.Millisecond))
				first = false
			}
			out.WriteString(chunk.Response)
		}
		if chunk.Done {
			break
		}
	}
	if out.Len() == 0 {
		return "", fmt.Errorf("empty ollama response")
	}
	return out.String(), nil
}

func (s *store) askAI(userID string, overlay bool) askResult {
	base := s.advise(userID)
	if base.Needs == nil {
		base.Needs = []string{}
	}
	if base.Suggestions == nil {
		base.Suggestions = []pickSuggestion{}
	}
	if !overlay {
		return base
	}
	s.mu.RLock()
	leagueCtx := s.leagueAIContextLocked()
	kind := formatKind(s.slots())
	s.mu.RUnlock()
	payload, _ := json.Marshal(map[string]any{
		"league":      leagueCtx,
		"format":      kind,
		"rosterNeeds": base.Needs,
		"suggestions": base.Suggestions,
		"narrative":   base.Narrative,
		"manager":     base.For,
	})
	prompt := "You are a " + kind + " fantasy football draft assistant. League context: " + leagueCtx + ". Using this JSON, pick one player and explain in 2 short sentences why, considering both keeper value and this-season value for THIS league's roster, and that extras who cannot start are wasted. Do not assume 2QB unless format is 2QB or Superflex. Return JSON {\"name\": \"\", \"narrative\": \"\"} only.\n" + string(payload)
	narrative, err := completeLLMOpts(prompt, llmOpts{Format: "json", Predict: 80, Label: "ask"})
	if err != nil || narrative == "" {
		log.Printf("ask overlay: %v", err)
		return base
	}
	var parsed struct {
		Name      string `json:"name"`
		Narrative string `json:"narrative"`
	}
	text := extractJSON(narrative)
	if json.Unmarshal([]byte(text), &parsed) == nil && parsed.Narrative != "" {
		base.Narrative = parsed.Narrative
		base.Source = aiModel()
		if parsed.Name != "" {
			for i, sug := range base.Suggestions {
				if strings.EqualFold(sug.Name, parsed.Name) && i != 0 {
					base.Suggestions[0], base.Suggestions[i] = base.Suggestions[i], base.Suggestions[0]
					break
				}
			}
		}
		return base
	}
	base.Narrative = strings.TrimSpace(narrative)
	base.Source = aiModel()
	return base
}

func applyOverlay(team *teamCard, reason string, score float64) {
	team.Grade.Reason = reason
	if score <= 0 {
		return
	}
	adj := clamp(score, team.Grade.Score-8, team.Grade.Score+8)
	adj = clamp(adj, 12, 99)
	team.Grade.AIScore = float64(int(adj*10)) / 10
	team.Grade.AILetter = letter(adj)
	team.Grade.AIDelta = float64(int((adj-team.Grade.Score)*10)) / 10
}

func (s *store) gradeWithAI() gradeReport {
	report := s.gradeReport()
	report.AISource = aiModel()
	type overlay struct {
		i      int
		reason string
		score  float64
		err    error
		took   time.Duration
	}
	n := len(report.Teams)
	workers := overlayWorkers()
	src, model := llmSource()
	s.mu.RLock()
	leagueCtx := s.leagueAIContextLocked()
	kind := formatKind(s.slots())
	s.mu.RUnlock()
	start := time.Now()
	log.Printf("ai overlay start teams=%d source=%s model=%s timeout=%s workers=%d format=%s", n, src, model, ollamaTimeout(), workers, kind)
	ch := make(chan overlay, n)
	sem := make(chan struct{}, workers)
	var wg sync.WaitGroup
	for i, team := range report.Teams {
		wg.Add(1)
		go func(i int, team teamCard) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			t0 := time.Now()
			log.Printf("ai overlay %s: generating", team.Name)
			reason, score, err := gradeOneTeam(team, leagueCtx, kind)
			ch <- overlay{i: i, reason: reason, score: score, err: err, took: time.Since(t0)}
		}(i, team)
	}
	go func() {
		wg.Wait()
		close(ch)
	}()
	failed := 0
	for item := range ch {
		name := report.Teams[item.i].Name
		if item.err != nil {
			failed++
			log.Printf("ai overlay %s: failed after %s: %v", name, item.took.Round(time.Millisecond), item.err)
			continue
		}
		log.Printf("ai overlay %s: ok in %s", name, item.took.Round(time.Millisecond))
		applyOverlay(&report.Teams[item.i], item.reason, item.score)
	}
	log.Printf("ai overlay done elapsed=%s ok=%d failed=%d", time.Since(start).Round(time.Millisecond), n-failed, failed)
	if n > 0 && failed == n {
		report.AIError = "AI overlay failed. Formula grades are live."
	} else if failed > 0 {
		report.AIError = "AI overlay missed some teams; Formula used for those."
	}
	return report
}

func gradeOneTeam(team teamCard, leagueCtx, kind string) (string, float64, error) {
	players := make([]map[string]any, 0)
	for _, p := range team.Players {
		if p.Name == "" {
			continue
		}
		players = append(players, map[string]any{
			"name":   p.Name,
			"pos":    p.Position,
			"round":  p.Round,
			"keeper": p.IsKeeper,
			"kRank":  p.KeeperRank,
			"sRank":  p.SeasonRank,
		})
	}
	payload, _ := json.Marshal(map[string]any{
		"league":  leagueCtx,
		"format":  kind,
		"team":    team.TeamName,
		"manager": team.Name,
		"formula": team.Grade.Score,
		"letter":  team.Grade.Letter,
		"needs":   uniqueStrings(team.Grade.Needs),
		"players": players,
	})
	prompt := `You grade one fantasy team in a ` + kind + ` league. Context: ` + leagueCtx + `. Copy this shape exactly.
Example: {"score":80.5,"reason":"Late-round Herbert is a steal but there is no WR."}
Formula score is ` + fmt.Sprintf("%.1f", team.Grade.Score) + `. Move it by at most 8. Reason: one plain sentence, 20 words max. Judge depth against THIS league's starter slots, not a generic 2QB league.
` + string(payload)
	raw, err := completeLLMOpts(prompt, llmOpts{Format: "json", Predict: 120, Label: team.Name})
	if err != nil {
		return "", 0, err
	}
	var parsed struct {
		Score  float64 `json:"score"`
		Reason string  `json:"reason"`
	}
	if json.Unmarshal([]byte(extractJSON(raw)), &parsed) == nil && (parsed.Reason != "" || parsed.Score > 0) {
		return collapseRepeats(truncate(strings.TrimSpace(parsed.Reason), 220)), parsed.Score, nil
	}
	reason, score := parseScoreReason(raw)
	if reason == "" && score == 0 {
		log.Printf("ai unparsed for %s: %q", team.Name, truncate(strings.TrimSpace(raw), 300))
		return "", 0, fmt.Errorf("unparsed")
	}
	return reason, score, nil
}

var (
	scoreLine  = regexp.MustCompile(`(?i)SCORE:\s*([0-9]+(?:\.[0-9]+)?)`)
	reasonLine = regexp.MustCompile(`(?i)REASON:\s*(.+)`)
)

func parseScoreReason(raw string) (string, float64) {
	score := 0.0
	if m := scoreLine.FindStringSubmatch(raw); len(m) == 2 {
		fmt.Sscanf(m[1], "%f", &score)
	}
	reason := ""
	if m := reasonLine.FindStringSubmatch(raw); len(m) == 2 {
		reason = m[1]
	}
	reason = collapseRepeats(strings.TrimSpace(reason))
	if cut := strings.IndexAny(reason, "\n"); cut >= 0 {
		reason = reason[:cut]
	}
	return truncate(reason, 220), score
}

func collapseRepeats(s string) string {
	words := strings.Fields(s)
	out := make([]string, 0, len(words))
	prev := ""
	n := 0
	for _, w := range words {
		if strings.EqualFold(w, prev) {
			n++
			if n >= 2 {
				continue
			}
		} else {
			prev = w
			n = 1
		}
		out = append(out, w)
	}
	return strings.Join(out, " ")
}

func completeChat(baseURL, apiKey, model, prompt string, opts llmOpts) (string, error) {
	reqBody := chatRequest{
		Model:    model,
		Messages: []chatMessage{{Role: "user", Content: prompt}},
	}
	if opts.Format == "json" {
		reqBody.ResponseFormat = &responseFormat{Type: "json_object"}
		reqBody.Messages = []chatMessage{
			{Role: "system", Content: "Return compact JSON only."},
			{Role: "user", Content: prompt},
		}
	}
	if opts.Predict > 0 {
		reqBody.MaxCompletionTokens = opts.Predict
	}
	if !strings.Contains(strings.ToLower(model), "gpt-5") {
		temp := 0.3
		reqBody.Temperature = &temp
	} else {
		reqBody.ReasoningEffort = "low"
	}
	body, _ := json.Marshal(reqBody)
	endpoint := strings.TrimRight(baseURL, "/") + "/chat/completions"
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 90 * time.Second}
	res, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	if res.StatusCode >= 300 {
		return "", fmt.Errorf("openai %s: %s", res.Status, truncate(string(raw), 240))
	}
	var parsed chatResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", err
	}
	if len(parsed.Choices) == 0 {
		return "", fmt.Errorf("empty llm response")
	}
	content := strings.TrimSpace(parsed.Choices[0].Message.Content)
	if content == "" {
		return "", fmt.Errorf("empty llm content (%s)", parsed.Choices[0].FinishReason)
	}
	return content, nil
}

func extractJSON(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "{") || strings.HasPrefix(s, "[") {
		return s
	}
	startObj := strings.Index(s, "{")
	startArr := strings.Index(s, "[")
	start := startObj
	if startArr >= 0 && (start < 0 || startArr < start) {
		start = startArr
	}
	if start < 0 {
		return s
	}
	open, close := '{', '}'
	if s[start] == '[' {
		open, close = '[', ']'
	}
	depth := 0
	for i := start; i < len(s); i++ {
		switch s[i] {
		case byte(open):
			depth++
		case byte(close):
			depth--
			if depth == 0 {
				return s[start : i+1]
			}
		}
	}
	end := strings.LastIndex(s, string(close))
	if end > start {
		return s[start : end+1]
	}
	return s
}

func firstEnv(keys ...string) string {
	for _, key := range keys {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			return v
		}
	}
	return ""
}

func uniqueStrings(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
