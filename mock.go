package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var draftIDPat = regexp.MustCompile(`\d{12,}`)

func snakeSlot(pickNo, teams int, draftType string) int {
	if teams <= 0 || pickNo <= 0 {
		return 1
	}
	round := (pickNo-1)/teams + 1
	idx := (pickNo - 1) % teams
	linear := strings.Contains(strings.ToLower(draftType), "linear")
	if !linear && round%2 == 0 {
		return teams - idx
	}
	return idx + 1
}

func parseDraftID(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if matches := draftIDPat.FindAllString(raw, -1); len(matches) > 0 {
		best := matches[0]
		for _, m := range matches {
			if len(m) >= len(best) {
				best = m
			}
		}
		return best
	}
	if strings.Contains(raw, "://") || strings.HasPrefix(raw, "sleeper.com") || strings.Contains(raw, "/") {
		if !strings.Contains(raw, "://") {
			raw = "https://" + raw
		}
		if u, err := url.Parse(raw); err == nil && u.Path != "" {
			parts := strings.Split(strings.Trim(u.Path, "/"), "/")
			if len(parts) > 0 {
				raw = parts[len(parts)-1]
			}
		}
	}
	if i := strings.IndexAny(raw, "?#"); i >= 0 {
		raw = raw[:i]
	}
	return strings.TrimSpace(raw)
}

func refreshMock(st *store, client *sleeperClient, draftID string, events *hub) error {
	var draft sleeperDraft
	if err := client.get("/draft/"+draftID, &draft); err != nil {
		return fmt.Errorf("mock draft: %w", err)
	}
	if draft.DraftID == "" {
		draft.DraftID = draftID
	}
	var picks []sleeperPick
	if err := client.get("/draft/"+draftID+"/picks", &picks); err != nil {
		return fmt.Errorf("mock picks: %w", err)
	}
	users := st.cachedUsers()
	needFetch := len(users) == 0
	if !needFetch {
		seen := map[string]bool{}
		for _, u := range users {
			seen[u.UserID] = true
		}
		for _, p := range picks {
			if p.PickedBy != "" && !seen[p.PickedBy] {
				needFetch = true
				break
			}
		}
	}
	if needFetch {
		fetched, err := fetchDraftUsers(client, draft, picks)
		if err != nil {
			return err
		}
		users = fetched
	}
	if st.applyMock(draft, users, picks) {
		snap := st.snapshot()
		st.rememberMock(snap)
		raw, _ := json.Marshal(snap)
		events.broadcast(raw)
		n := 0
		for _, p := range picks {
			if p.PlayerID != "" {
				n++
			}
		}
		log.Printf("mock %s %s picks %d clock %v", draft.DraftID, draft.Status, n, draft.LastPicked)
	}
	return nil
}

func (s *store) cachedUsers() []sleeperUser {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]sleeperUser, 0, len(s.userCache))
	for _, u := range s.userCache {
		out = append(out, u)
	}
	return out
}

func (s *store) gradeMock(client *sleeperClient, draftID string, withAI bool) (gradeReport, error) {
	draftID = parseDraftID(draftID)
	if draftID == "" {
		return gradeReport{}, fmt.Errorf("mock draft id required")
	}
	var draft sleeperDraft
	if err := client.get("/draft/"+draftID, &draft); err != nil {
		return gradeReport{}, fmt.Errorf("mock draft: %w", err)
	}
	if draft.DraftID == "" {
		draft.DraftID = draftID
	}
	var picks []sleeperPick
	if err := client.get("/draft/"+draftID+"/picks", &picks); err != nil {
		return gradeReport{}, fmt.Errorf("mock picks: %w", err)
	}
	users, err := fetchDraftUsers(client, draft, picks)
	if err != nil {
		return gradeReport{}, err
	}
	mock := s.newMockStore(draft, users, picks)
	report := mock.gradeReport()
	report.Mock = true
	report.DraftID = draft.DraftID
	report.Title = draftTitle(draft)
	if withAI {
		ai := mock.gradeWithAI()
		ai.Mock = true
		ai.DraftID = draft.DraftID
		ai.Title = report.Title
		return ai, nil
	}
	return report, nil
}

func (s *store) newMockStore(draft sleeperDraft, fetched []sleeperUser, picks []sleeperPick) *store {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return &store{
		lists:      s.lists,
		league:     s.league,
		draft:      draft,
		users:      mockSlotUsers(draft, fetched, picks),
		pickList:   append([]sleeperPick{}, picks...),
		youUserID:  s.youUserID,
		mockBySlot: true,
	}
}

func fetchDraftUsers(client *sleeperClient, draft sleeperDraft, picks []sleeperPick) ([]sleeperUser, error) {
	if draft.LeagueID != "" {
		var users []sleeperUser
		if err := client.get("/league/"+draft.LeagueID+"/users", &users); err == nil && len(users) > 0 {
			return users, nil
		}
	}
	seen := map[string]bool{}
	var users []sleeperUser
	for _, p := range picks {
		if p.PickedBy == "" || seen[p.PickedBy] {
			continue
		}
		seen[p.PickedBy] = true
		var user sleeperUser
		if err := client.get("/user/"+p.PickedBy, &user); err != nil {
			continue
		}
		if user.UserID != "" {
			users = append(users, user)
		}
	}
	for uid := range draft.DraftOrder {
		if uid == "" || seen[uid] {
			continue
		}
		seen[uid] = true
		var user sleeperUser
		if err := client.get("/user/"+uid, &user); err != nil {
			continue
		}
		if user.UserID != "" {
			users = append(users, user)
		}
	}
	return users, nil
}

func mockSlotUsers(draft sleeperDraft, fetched []sleeperUser, picks []sleeperPick) map[string]sleeperUser {
	byID := map[string]sleeperUser{}
	for _, u := range fetched {
		byID[u.UserID] = u
	}
	slotToUser := map[int]string{}
	for uid, slot := range draft.DraftOrder {
		if slot > 0 {
			slotToUser[slot] = uid
		}
	}
	maxSlot := settingsInt(draft.Settings, "teams")
	for _, p := range picks {
		if p.DraftSlot > maxSlot {
			maxSlot = p.DraftSlot
		}
		if p.DraftSlot > 0 && p.PickedBy != "" {
			if _, ok := slotToUser[p.DraftSlot]; !ok {
				slotToUser[p.DraftSlot] = p.PickedBy
			}
		}
	}
	if maxSlot == 0 {
		maxSlot = 10
	}
	out := map[string]sleeperUser{}
	for slot := 1; slot <= maxSlot; slot++ {
		id := slotID(slot)
		user := sleeperUser{UserID: id, DisplayName: "Slot " + strconv.Itoa(slot)}
		if uid, ok := slotToUser[slot]; ok {
			if real, found := byID[uid]; found {
				user.DisplayName = real.DisplayName
				user.Avatar = real.Avatar
				user.Metadata = real.Metadata
			}
		}
		out[id] = user
	}
	return out
}

func draftTitle(d sleeperDraft) string {
	if d.Metadata != nil {
		if name, ok := d.Metadata["name"].(string); ok && strings.TrimSpace(name) != "" {
			return strings.TrimSpace(name)
		}
	}
	if d.Type != "" {
		return d.Type + " mock"
	}
	return "Mock draft"
}

func readMockID(rBody []byte, queryID string) string {
	id := parseDraftID(queryID)
	if id != "" {
		return id
	}
	var body struct {
		ID   string `json:"id"`
		Mock string `json:"mock"`
	}
	if json.Unmarshal(rBody, &body) == nil {
		if body.ID != "" {
			return parseDraftID(body.ID)
		}
		return parseDraftID(body.Mock)
	}
	return ""
}

type mockHistoryEntry struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Season    string    `json:"season,omitempty"`
	Status    string    `json:"status"`
	PickCount int       `json:"pickCount"`
	YouLetter string    `json:"youLetter,omitempty"`
	YouScore  float64   `json:"youScore,omitempty"`
	SavedAt   time.Time `json:"savedAt"`
}

type mockHistoryFile struct {
	Mocks []mockHistoryEntry `json:"mocks"`
}

func (s *store) mocksPath() string {
	if s.settingsPath == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(s.settingsPath), "mocks.json")
}

func (s *store) mockHistory() []mockHistoryEntry {
	if s.db != nil {
		rows := s.loadMocksDB()
		if rows == nil {
			return []mockHistoryEntry{}
		}
		return rows
	}
	path := s.mocksPath()
	if path == "" {
		return []mockHistoryEntry{}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return []mockHistoryEntry{}
	}
	var file mockHistoryFile
	if json.Unmarshal(raw, &file) != nil || file.Mocks == nil {
		return []mockHistoryEntry{}
	}
	return file.Mocks
}

func (s *store) rememberMock(snap boardSnapshot) {
	id := parseDraftID(snap.DraftID)
	if !snap.Mock || id == "" {
		return
	}
	path := s.mocksPath()
	entry := mockHistoryEntry{
		ID:        id,
		Title:     snap.LeagueName,
		Season:    snap.Season,
		Status:    snap.DraftStatus,
		PickCount: snap.PickCount,
		SavedAt:   time.Now(),
	}
	if entry.Title == "" {
		entry.Title = "Mock draft"
	}
	prev := s.mockHistory()
	keptLetter, keptScore := "", 0.0
	rest := make([]mockHistoryEntry, 0, len(prev))
	for _, row := range prev {
		if row.ID == id {
			keptLetter, keptScore = row.YouLetter, row.YouScore
			continue
		}
		rest = append(rest, row)
	}
	if entry.YouLetter == "" {
		entry.YouLetter = keptLetter
		entry.YouScore = keptScore
	}
	next := append([]mockHistoryEntry{entry}, rest...)
	if len(next) > 40 {
		next = next[:40]
	}
	_ = s.saveMocksDB(next)
	if path == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	raw, err := json.MarshalIndent(mockHistoryFile{Mocks: next}, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(path, raw, 0o644)
}

func (s *store) rememberMockGrade(report gradeReport) {
	if !report.Mock {
		return
	}
	id := parseDraftID(report.DraftID)
	if id == "" {
		return
	}
	var you teamCard
	for _, t := range report.Teams {
		if t.IsYou {
			you = t
			break
		}
	}
	if you.UserID == "" && len(report.Teams) > 0 {
		you = report.Teams[0]
	}
	path := s.mocksPath()
	next := s.mockHistory()
	found := false
	for i, row := range next {
		if row.ID != id {
			continue
		}
		next[i].YouLetter = you.Grade.Letter
		next[i].YouScore = you.Grade.Score
		next[i].SavedAt = time.Now()
		if report.Title != "" {
			next[i].Title = report.Title
		}
		found = true
		break
	}
	if !found {
		return
	}
	_ = s.saveMocksDB(next)
	if path == "" {
		return
	}
	raw, err := json.MarshalIndent(mockHistoryFile{Mocks: next}, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(path, raw, 0o644)
}

func (s *store) forgetMock(id string) {
	id = parseDraftID(id)
	if id == "" {
		return
	}
	path := s.mocksPath()
	next := make([]mockHistoryEntry, 0)
	for _, row := range s.mockHistory() {
		if row.ID != id {
			next = append(next, row)
		}
	}
	_ = s.saveMocksDB(next)
	if path == "" {
		return
	}
	raw, err := json.MarshalIndent(mockHistoryFile{Mocks: next}, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(path, raw, 0o644)
}
