package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	_ "embed"
)

//go:embed data/rankings.csv
var embeddedKeeper []byte

//go:embed data/season.csv
var embeddedSeasonSF []byte

//go:embed data/season-1qb.csv
var embeddedSeason1QB []byte

const (
	defaultLeagueID  = "1389347096515059712"
	defaultDraftID   = "1389347096515059713"
	defaultYouUserID = "739209772242522112"
)

type hub struct {
	mu      sync.Mutex
	clients map[chan []byte]struct{}
}

func newHub() *hub {
	return &hub{clients: map[chan []byte]struct{}{}}
}

func (h *hub) add() chan []byte {
	ch := make(chan []byte, 8)
	h.mu.Lock()
	h.clients[ch] = struct{}{}
	h.mu.Unlock()
	return ch
}

func (h *hub) remove(ch chan []byte) {
	h.mu.Lock()
	delete(h.clients, ch)
	h.mu.Unlock()
	close(ch)
}

func (h *hub) broadcast(payload []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.clients {
		select {
		case ch <- payload:
		default:
			select {
			case <-ch:
			default:
			}
			select {
			case ch <- payload:
			default:
			}
		}
	}
}

func main() {
	loadDotEnv()
	dataDir := resolveDataDir()
	leagueIDs := splitIDs(env("SLEEPER_LEAGUE_ID", defaultLeagueID), defaultLeagueID)
	seedDraft := env("SLEEPER_DRAFT_ID", defaultDraftID)
	port := env("PORT", "8791")
	pollEvery := 2 * time.Second

	client := newSleeperClient()
	youUserID := resolveSleeperUserID(client, env("SLEEPER_USER_ID", defaultYouUserID))
	log.Printf("you sleeper id %s", youUserID)
	playersPath := filepath.Join(dataDir, "players-nfl.json")
	if _, err := os.Stat(playersPath); err != nil {
		fallback := filepath.Join("..", "data", "players-nfl.json")
		if _, err := os.Stat(fallback); err == nil {
			playersPath = fallback
		}
	}
	players, err := loadPlayers(playersPath, client)
	if err != nil {
		log.Fatalf("players: %v", err)
	}

	keeper, err := parseRankings(embeddedKeeper, "keeper")
	if err != nil {
		log.Fatalf("keeper rankings: %v", err)
	}
	seasonSF, err := parseRankings(embeddedSeasonSF, "season")
	if err != nil {
		log.Fatalf("superflex season rankings: %v", err)
	}
	season1QB, err := parseRankings(embeddedSeason1QB, "season1qb")
	if err != nil {
		log.Fatalf("1qb season rankings: %v", err)
	}
	keeper = matchPlayers(keeper, players)
	seasonSF = matchPlayers(seasonSF, players)
	season1QB = matchPlayers(season1QB, players)
	st := newStore([]namedList{
		{id: "season1qb", name: "This season · 1QB", rows: season1QB},
		{id: "season", name: "Superflex · This season", rows: seasonSF},
		{id: "keeper", name: "Superflex · Keeper", rows: keeper},
	}, youUserID, filepath.Join(dataDir, "manual.json"), filepath.Join(dataDir, "settings.json"), leagueIDs, seedDraft)
	st.hydrateLeagues(client)
	log.Printf("sqlite %s", filepath.Join(dataDir, "chopper.db"))
	events := newHub()
	var refreshMu sync.Mutex

	refresh := func() error {
		refreshMu.Lock()
		defer refreshMu.Unlock()
		if mockID := st.watchedID(); mockID != "" {
			return refreshMock(st, client, mockID, events)
		}
		leagueID, draftID := st.activeIDs()
		if leagueID == "" {
			return fmt.Errorf("no league configured")
		}
		if b, ok := st.loadBundle(leagueID); ok && strings.EqualFold(b.Draft.Status, "complete") && time.Since(b.Updated) < 30*time.Minute {
			st.rememberLeague(b.League, b.Draft)
			if st.apply(b.League, b.Draft, b.Users, b.Picks) {
				raw, _ := json.Marshal(st.snapshot())
				events.broadcast(raw)
			}
			return nil
		}
		league, draft, users, picks, err := fetchLive(client, leagueID, draftID)
		if err != nil {
			if b, ok := st.loadBundle(leagueID); ok {
				log.Printf("sleeper %v; using cached league %s", err, leagueID)
				st.rememberLeague(b.League, b.Draft)
				if st.apply(b.League, b.Draft, b.Users, b.Picks) {
					raw, _ := json.Marshal(st.snapshot())
					events.broadcast(raw)
				}
				return nil
			}
			return err
		}
		st.rememberLeague(league, draft)
		st.saveBundle(leagueID, league, draft, users, picks)
		if st.apply(league, draft, users, picks) {
			raw, _ := json.Marshal(st.snapshot())
			events.broadcast(raw)
		}
		return nil
	}

	if err := refresh(); err != nil {
		log.Fatalf("sleeper bootstrap: %v", err)
	}
	cfg := st.settingsSnapshot()
	names := make([]string, 0, len(cfg.Leagues))
	for _, row := range cfg.Leagues {
		label := row.Name
		if label == "" {
			label = row.ID
		}
		if row.ID == cfg.Active {
			label += " (active)"
		}
		names = append(names, label)
	}
	log.Printf("leagues: %s", strings.Join(names, ", "))
	snap := st.snapshot()
	log.Printf("board ready: 1qb %d / sf-season %d / keeper %d, sleeper taken %d",
		len(snap.Lists[0].Players), len(snap.Lists[1].Players), len(snap.Lists[2].Players), snap.PickCount)

	go func() {
		for {
			if err := refresh(); err != nil {
				log.Printf("poll: %v", err)
			}
			wait := pollEvery
			if st.pollIdle() {
				wait = 45 * time.Second
			}
			time.Sleep(wait)
		}
	}()

	mux := http.NewServeMux()
	mux.HandleFunc("/api/grades", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("ai") == "1" {
			report := st.gradeWithAI()
			st.rememberMockGrade(report)
			writeJSON(w, report)
			return
		}
		report := st.gradeReport()
		st.rememberMockGrade(report)
		writeJSON(w, report)
	})
	mux.HandleFunc("/api/grades/ai", func(w http.ResponseWriter, r *http.Request) {
		report := st.gradeWithAI()
		st.rememberMockGrade(report)
		writeJSON(w, report)
	})
	mux.HandleFunc("/api/watch", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			writeJSON(w, st.snapshot())
			return
		}
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		id := parseDraftID(r.URL.Query().Get("id"))
		if id == "" {
			raw, _ := io.ReadAll(r.Body)
			id = readMockID(raw, "")
		}
		st.setWatch(id)
		if err := refresh(); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		raw, _ := json.Marshal(st.snapshot())
		events.broadcast(raw)
		writeJSON(w, st.snapshot())
	})
	mux.HandleFunc("/api/mocks", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			writeJSON(w, st.mockHistory())
		case http.MethodDelete:
			id := parseDraftID(r.URL.Query().Get("id"))
			if id == "" {
				http.Error(w, "mock id required", http.StatusBadRequest)
				return
			}
			st.forgetMock(id)
			writeJSON(w, st.mockHistory())
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	})
	mux.HandleFunc("/api/mock", func(w http.ResponseWriter, r *http.Request) {
		id := parseDraftID(r.URL.Query().Get("id"))
		if id == "" {
			raw, _ := io.ReadAll(r.Body)
			id = readMockID(raw, "")
		}
		report, err := st.gradeMock(client, id, r.URL.Query().Get("ai") == "1")
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		writeJSON(w, report)
	})
	mux.HandleFunc("/api/mock/ai", func(w http.ResponseWriter, r *http.Request) {
		id := parseDraftID(r.URL.Query().Get("id"))
		if id == "" {
			raw, _ := io.ReadAll(r.Body)
			id = readMockID(raw, "")
		}
		report, err := st.gradeMock(client, id, true)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		writeJSON(w, report)
	})
	mux.HandleFunc("/api/teams", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, st.gradeReport())
	})
	mux.HandleFunc("/api/ask", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost && r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		writeJSON(w, st.askAI(r.URL.Query().Get("user"), r.URL.Query().Get("overlay") == "1"))
	})
	mux.HandleFunc("/api/sim", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost && r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		runs := 0
		if v := r.URL.Query().Get("runs"); v != "" {
			fmt.Sscanf(v, "%d", &runs)
		}
		if r.Method == http.MethodPost && runs == 0 {
			runs = 1
		}
		if runs > 25 {
			runs = 25
		}
		writeJSON(w, st.simulateSeason(client, runs, r.URL.Query().Get("ai") == "1"))
	})
	mux.HandleFunc("/api/board", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("refresh") == "1" || st.watchedID() != "" {
			if err := refresh(); err != nil {
				log.Printf("board refresh: %v", err)
			}
		}
		writeJSON(w, st.snapshot())
	})
	mux.HandleFunc("/api/leagues", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			writeJSON(w, st.settingsSnapshot())
		case http.MethodPost:
			var body struct {
				ID     string `json:"id"`
				Select string `json:"select"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			if sel := parseLeagueID(body.Select); sel != "" {
				if !st.selectLeague(sel) {
					http.Error(w, "league not found", http.StatusNotFound)
					return
				}
			} else {
				id := parseLeagueID(body.ID)
				if id == "" {
					http.Error(w, "league id required", http.StatusBadRequest)
					return
				}
				entry, err := client.resolveLeague(id)
				if err != nil {
					log.Printf("resolve league %s: %v", id, err)
					entry = leagueEntry{ID: id}
				}
				if err := st.addLeague(entry); err != nil {
					http.Error(w, err.Error(), http.StatusInternalServerError)
					return
				}
			}
			if err := refresh(); err != nil {
				log.Printf("league refresh: %v", err)
			}
			raw, _ := json.Marshal(st.snapshot())
			events.broadcast(raw)
			writeJSON(w, st.snapshot())
		case http.MethodDelete:
			id := parseLeagueID(r.URL.Query().Get("id"))
			if id == "" {
				http.Error(w, "league id required", http.StatusBadRequest)
				return
			}
			if err := st.removeLeague(id); err != nil {
				http.Error(w, "keep at least one league", http.StatusBadRequest)
				return
			}
			if err := refresh(); err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
			raw, _ := json.Marshal(st.snapshot())
			events.broadcast(raw)
			writeJSON(w, st.snapshot())
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	})
	mux.HandleFunc("/api/players/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/players/"), "/toggle")
		id = strings.Trim(id, "/")
		row, err := st.toggle(id)
		if err != nil {
			http.Error(w, "player not found", http.StatusNotFound)
			return
		}
		raw, _ := json.Marshal(st.snapshot())
		events.broadcast(raw)
		writeJSON(w, row)
	})
	mux.HandleFunc("/api/events", func(w http.ResponseWriter, r *http.Request) {
		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "stream unsupported", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache, no-transform")
		w.Header().Set("Connection", "keep-alive")
		w.Header().Set("X-Accel-Buffering", "no")
		ch := events.add()
		defer events.remove(ch)
		if raw, err := json.Marshal(st.snapshot()); err == nil {
			fmt.Fprintf(w, "data: %s\n\n", raw)
			flusher.Flush()
		}
		keepalive := time.NewTicker(15 * time.Second)
		defer keepalive.Stop()
		for {
			select {
			case <-r.Context().Done():
				return
			case payload, ok := <-ch:
				if !ok {
					return
				}
				fmt.Fprintf(w, "data: %s\n\n", payload)
				flusher.Flush()
			case <-keepalive.C:
				fmt.Fprintf(w, ": ping\n\n")
				flusher.Flush()
			}
		}
	})

	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok ask=instant\n"))
	})
	mux.HandleFunc("/api/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok ask=instant\n"))
	})

	dist := filepath.Join("web", "dist")
	if info, err := os.Stat(dist); err == nil && info.IsDir() {
		fileServer := http.FileServer(http.Dir(dist))
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/api/") {
				http.NotFound(w, r)
				return
			}
			path := filepath.Join(dist, filepath.Clean(r.URL.Path))
			if _, err := os.Stat(path); err == nil && !isDir(path) {
				fileServer.ServeHTTP(w, r)
				return
			}
			http.ServeFile(w, r, filepath.Join(dist, "index.html"))
		})
	}

	handler := cors(mux)
	host := env("HOST", "0.0.0.0")
	addr := host + ":" + port
	if src, model := llmSource(); src == "openai" {
		log.Printf("llm openai (%s)", model)
	} else {
		log.Printf("llm ollama %s (%s)", env("OLLAMA_URL", defaultOllamaURL), model)
	}
	log.Printf("listening on http://%s", addr)
	if err := http.ListenAndServe(addr, handler); err != nil {
		log.Fatal(err)
	}
}

func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func env(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return strings.Trim(v, `"'`)
	}
	return fallback
}

func fetchLive(client *sleeperClient, leagueID, draftID string) (sleeperLeague, sleeperDraft, []sleeperUser, []sleeperPick, error) {
	var league sleeperLeague
	var draft sleeperDraft
	var users []sleeperUser
	var picks []sleeperPick
	if err := client.get("/league/"+leagueID, &league); err != nil {
		return league, draft, users, picks, err
	}
	if draftID == "" {
		draftID = league.DraftID
	}
	if draftID == "" {
		var drafts []sleeperDraft
		if err := client.get("/league/"+leagueID+"/drafts", &drafts); err == nil && len(drafts) > 0 {
			draftID = drafts[0].DraftID
		}
	}
	if err := client.get("/draft/"+draftID, &draft); err != nil {
		return league, draft, users, picks, err
	}
	if err := client.get("/league/"+leagueID+"/users", &users); err != nil {
		return league, draft, users, picks, err
	}
	if err := client.get("/draft/"+draftID+"/picks", &picks); err != nil {
		return league, draft, users, picks, err
	}
	return league, draft, users, picks, nil
}

func loadDotEnv() {
	paths := []string{".env"}
	if wd, err := os.Getwd(); err == nil {
		paths = append(paths, filepath.Join(wd, ".env"), filepath.Join(wd, "..", ".env"))
	}
	seen := map[string]bool{}
	for _, p := range paths {
		abs, err := filepath.Abs(p)
		if err != nil || seen[abs] {
			continue
		}
		seen[abs] = true
		raw, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(raw), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			key, val, ok := strings.Cut(line, "=")
			if !ok {
				continue
			}
			key = strings.TrimSpace(key)
			val = strings.Trim(strings.TrimSpace(val), `"'`)
			if key == "" || os.Getenv(key) != "" {
				continue
			}
			_ = os.Setenv(key, val)
		}
	}
}

func resolveDataDir() string {
	candidates := []string{"data", filepath.Join("board", "data")}
	for _, dir := range candidates {
		if _, err := os.Stat(filepath.Join(dir, "rankings.csv")); err == nil {
			return dir
		}
	}
	_ = os.MkdirAll("data", 0o755)
	return "data"
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
