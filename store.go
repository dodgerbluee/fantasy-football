package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type playerList struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Available int       `json:"available"`
	Taken     int       `json:"taken"`
	Unmatched int       `json:"unmatched"`
	Players   []ranking `json:"players"`
}

type boardSnapshot struct {
	LeagueName     string         `json:"leagueName"`
	LeagueID       string         `json:"leagueId"`
	AvatarURL      string         `json:"avatarUrl,omitempty"`
	DraftID        string         `json:"draftId"`
	DraftStatus    string         `json:"draftStatus"`
	DraftType      string         `json:"draftType"`
	Season         string         `json:"season"`
	StartTime      *int64         `json:"startTime"`
	OnTheClock     string         `json:"onTheClock"`
	OnTheClockID   string         `json:"onTheClockId"`
	CurrentPickNo  int            `json:"currentPickNo"`
	PickCount      int            `json:"pickCount"`
	KeeperCount    int            `json:"keeperCount"`
	YouUserID      string         `json:"youUserId"`
	UpdatedAt      time.Time      `json:"updatedAt"`
	LastPick       *ranking       `json:"lastPick,omitempty"`
	Lists          []playerList   `json:"lists"`
	Mock           bool           `json:"mock"`
	Model          string         `json:"model"`
	Leagues        []leagueEntry  `json:"leagues,omitempty"`
	ActiveLeagueID string         `json:"activeLeagueId,omitempty"`
	Managers       []boardManager `json:"managers,omitempty"`
	PreferredList  string         `json:"preferredList,omitempty"`
}

type boardManager struct {
	UserID   string `json:"userId"`
	Name     string `json:"name"`
	TeamName string `json:"teamName"`
	IsYou    bool   `json:"isYou"`
	Slot     int    `json:"slot,omitempty"`
}

type namedList struct {
	id   string
	name string
	rows []ranking
}

type store struct {
	mu             sync.RWMutex
	lists          []namedList
	picks          map[string]sleeperPick
	pickList       []sleeperPick
	users          map[string]sleeperUser
	league         sleeperLeague
	draft          sleeperDraft
	manualSleeper  map[string]bool
	manualIDs      map[string]bool
	updatedAt      time.Time
	youUserID      string
	manualPath     string
	settingsPath   string
	fingerprint    string
	mockBySlot     bool
	mockDraftID    string
	homeLeague     sleeperLeague
	userCache      map[string]sleeperUser
	leagues        []leagueEntry
	activeLeagueID string
	db             *sql.DB
}

func newStore(lists []namedList, youUserID, manualPath, settingsPath string, seedLeagues []string, seedDraft string) *store {
	s := &store{
		lists:         lists,
		picks:         map[string]sleeperPick{},
		pickList:      nil,
		users:         map[string]sleeperUser{},
		manualSleeper: map[string]bool{},
		manualIDs:     map[string]bool{},
		youUserID:     youUserID,
		manualPath:    manualPath,
		settingsPath:  settingsPath,
		userCache:     map[string]sleeperUser{},
	}
	if settingsPath != "" {
		db, err := openDB(filepath.Join(filepath.Dir(settingsPath), "chopper.db"))
		if err != nil {
			log.Printf("sqlite: %v", err)
		} else {
			s.db = db
		}
	}
	s.migrateJSON()
	s.loadManual()
	s.loadSettings(seedLeagues, seedDraft)
	return s
}

func (s *store) pollIdle() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.mockDraftID != "" {
		return false
	}
	return strings.EqualFold(s.draft.Status, "complete")
}

func (s *store) apply(league sleeperLeague, draft sleeperDraft, users []sleeperUser, picks []sleeperPick) bool {
	fp := league.LeagueID + "|" + draft.DraftID + "|" + draft.Status + "|" + league.Metadata["on_the_clock_user_id"] + "|" + league.Metadata["current_pick_no"]
	for _, p := range picks {
		fp += fmt.Sprintf("|%d:%s:%s", p.PickNo, p.PlayerID, p.PickedBy)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.mockDraftID != "" {
		return false
	}
	if fp == s.fingerprint && len(s.users) == len(users) {
		return false
	}
	s.fingerprint = fp
	s.league = league
	s.homeLeague = league
	s.draft = draft
	s.mockBySlot = false
	s.users = map[string]sleeperUser{}
	for _, u := range users {
		s.users[u.UserID] = u
	}
	s.picks = map[string]sleeperPick{}
	s.pickList = append([]sleeperPick{}, picks...)
	for _, p := range picks {
		if p.PlayerID == "" {
			continue
		}
		s.picks[p.PlayerID] = p
	}
	s.updatedAt = time.Now()
	return true
}

func (s *store) setWatch(draftID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.mockDraftID = parseDraftID(draftID)
	s.fingerprint = ""
	if s.mockDraftID == "" {
		s.mockBySlot = false
	}
}

func (s *store) watchedID() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.mockDraftID
}

func (s *store) applyMock(draft sleeperDraft, fetched []sleeperUser, picks []sleeperPick) bool {
	fp := fmt.Sprintf("mock|%s|%v", draft.Status, draft.LastPicked)
	for _, p := range picks {
		fp += fmt.Sprintf("|%d:%s:%d", p.PickNo, p.PlayerID, p.DraftSlot)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.mockDraftID == "" {
		return false
	}
	if fp == s.fingerprint {
		return false
	}
	s.fingerprint = fp
	s.mockBySlot = true
	s.draft = draft
	for _, u := range fetched {
		if u.UserID != "" {
			s.userCache[u.UserID] = u
		}
	}
	cached := make([]sleeperUser, 0, len(s.userCache))
	for _, u := range s.userCache {
		cached = append(cached, u)
	}
	s.users = mockSlotUsers(draft, cached, picks)
	s.picks = map[string]sleeperPick{}
	s.pickList = append([]sleeperPick{}, picks...)
	for _, p := range picks {
		if p.PlayerID == "" {
			continue
		}
		s.picks[p.PlayerID] = p
	}
	if s.league.Name == "" || s.mockBySlot {
		title := draftTitle(draft)
		s.league.Name = title
		if draft.Season != "" {
			s.league.Season = draft.Season
		}
	}
	s.updatedAt = time.Now()
	return true
}

func (s *store) findLocked(id string) (ranking, bool) {
	for _, list := range s.lists {
		for _, row := range list.rows {
			if row.ID == id {
				return row, true
			}
		}
	}
	return ranking{}, false
}

func (s *store) toggle(id string) (ranking, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	row, ok := s.findLocked(id)
	if !ok {
		return ranking{}, os.ErrNotExist
	}
	if row.SleeperID != "" {
		if _, drafted := s.picks[row.SleeperID]; drafted {
			return s.decorateLocked(row), nil
		}
		s.manualSleeper[row.SleeperID] = !s.manualSleeper[row.SleeperID]
		if !s.manualSleeper[row.SleeperID] {
			delete(s.manualSleeper, row.SleeperID)
		}
	} else {
		s.manualIDs[id] = !s.manualIDs[id]
		if !s.manualIDs[id] {
			delete(s.manualIDs, id)
		}
	}
	if err := s.saveManualLocked(); err != nil {
		return ranking{}, err
	}
	return s.decorateLocked(row), nil
}

func (s *store) snapshot() boardSnapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	keepers := 0
	for _, pick := range s.picks {
		if pick.IsKeeper {
			keepers++
		}
	}
	var last *ranking
	lastNo := 0
	outLists := make([]playerList, 0, len(s.lists))
	for _, list := range s.lists {
		players := make([]ranking, 0, len(list.rows))
		taken, unmatched := 0, 0
		for _, row := range list.rows {
			item := s.decorateLocked(row)
			if item.SleeperID == "" {
				unmatched++
			}
			if item.Taken {
				taken++
				if !item.IsKeeper && item.PickNo >= lastNo {
					copyRow := item
					last = &copyRow
					lastNo = item.PickNo
				}
			}
			players = append(players, item)
		}
		outLists = append(outLists, playerList{
			ID:        list.id,
			Name:      list.name,
			Available: len(players) - taken,
			Taken:     taken,
			Unmatched: unmatched,
			Players:   players,
		})
	}
	onClock, onClockID, pickNo := s.clockLocked()
	status := s.draft.Status
	if status == "in_progress" {
		status = "drafting"
	}
	season := s.league.Season
	if s.mockBySlot && s.draft.Season != "" {
		season = s.draft.Season
	}
	managers := make([]boardManager, 0, len(s.users))
	for id, user := range s.users {
		if id == "" || strings.EqualFold(user.DisplayName, "homelanderai") {
			continue
		}
		managers = append(managers, boardManager{
			UserID:   id,
			Name:     displayName(user),
			TeamName: teamName(user),
			IsYou:    id == s.youUserID,
			Slot:     s.slotOf(id),
		})
	}
	sort.Slice(managers, func(i, j int) bool {
		if managers[i].Slot != managers[j].Slot && managers[i].Slot > 0 && managers[j].Slot > 0 {
			return managers[i].Slot < managers[j].Slot
		}
		return managers[i].Name < managers[j].Name
	})
	return boardSnapshot{
		LeagueName:     s.league.Name,
		LeagueID:       s.league.LeagueID,
		AvatarURL:      avatarURL(s.league.Avatar),
		DraftID:        s.draft.DraftID,
		DraftStatus:    status,
		DraftType:      s.draft.Type,
		Season:         season,
		StartTime:      s.draft.StartTime,
		OnTheClock:     onClock,
		OnTheClockID:   onClockID,
		CurrentPickNo:  pickNo,
		PickCount:      len(s.picks),
		KeeperCount:    keepers,
		YouUserID:      s.youUserID,
		UpdatedAt:      s.updatedAt,
		LastPick:       last,
		Lists:          outLists,
		Mock:           s.mockBySlot,
		Model:          aiModel(),
		Leagues:        append([]leagueEntry{}, s.leagues...),
		ActiveLeagueID: s.activeLeagueID,
		Managers:       managers,
		PreferredList:  s.seasonListID(),
	}
}

func (s *store) clockLocked() (string, string, int) {
	if !s.mockBySlot {
		id := ""
		pickNo := 0
		if s.league.Metadata != nil {
			id = s.league.Metadata["on_the_clock_user_id"]
			pickNo = atoi(s.league.Metadata["current_pick_no"])
		}
		return displayName(s.users[id]), id, pickNo
	}
	if s.draft.Status == "complete" {
		return "", "", 0
	}
	maxPick := 0
	for _, p := range s.pickList {
		if p.PlayerID != "" && p.PickNo > maxPick {
			maxPick = p.PickNo
		}
	}
	next := maxPick + 1
	slot := snakeSlot(next, s.teamCount(), s.draft.Type)
	id := slotID(slot)
	name := displayName(s.users[id])
	if name == "" {
		name = "Slot " + strconv.Itoa(slot)
	}
	return name, id, next
}

func (s *store) decorateLocked(row ranking) ranking {
	if row.SleeperID != "" {
		if pick, ok := s.picks[row.SleeperID]; ok {
			owner := s.ownerID(pick)
			user := s.users[owner]
			if user.DisplayName == "" {
				user = s.users[pick.PickedBy]
			}
			row.Taken = true
			row.IsKeeper = pick.IsKeeper
			row.PickNo = pick.PickNo
			row.Round = pick.Round
			row.DraftSlot = pick.DraftSlot
			row.PickedBy = pick.PickedBy
			if row.PickedBy == "" {
				row.PickedBy = owner
			}
			row.PickedByName = displayName(user)
			row.TeamName = teamName(user)
			row.Manual = false
			return row
		}
		if s.manualSleeper[row.SleeperID] {
			row.Taken = true
			row.Manual = true
			row.PickedByName = "Manual"
			return row
		}
	}
	if s.manualIDs[row.ID] {
		row.Taken = true
		row.Manual = true
		row.PickedByName = "Manual"
	}
	return row
}

type manualFile struct {
	Sleeper []string `json:"sleeper"`
	IDs     []string `json:"ids"`
}

func (s *store) loadManual() {
	if raw, _, ok := s.kvGet("manual"); ok {
		s.parseManual([]byte(raw))
		return
	}
	raw, err := os.ReadFile(s.manualPath)
	if err != nil {
		return
	}
	s.parseManual(raw)
	_ = s.kvSet("manual", string(raw))
}

func (s *store) parseManual(raw []byte) {
	var file manualFile
	if err := json.Unmarshal(raw, &file); err != nil {
		var ids []string
		if json.Unmarshal(raw, &ids) != nil {
			return
		}
		file.IDs = ids
	}
	for _, id := range file.Sleeper {
		s.manualSleeper[id] = true
	}
	for _, id := range file.IDs {
		s.manualIDs[id] = true
	}
}

func (s *store) saveManualLocked() error {
	file := manualFile{Sleeper: []string{}, IDs: []string{}}
	for id, on := range s.manualSleeper {
		if on {
			file.Sleeper = append(file.Sleeper, id)
		}
	}
	for id, on := range s.manualIDs {
		if on {
			file.IDs = append(file.IDs, id)
		}
	}
	if raw, err := json.MarshalIndent(file, "", "  "); err == nil {
		_ = s.kvSet("manual", string(raw))
		if s.manualPath != "" {
			_ = os.MkdirAll(filepath.Dir(s.manualPath), 0o755)
			_ = os.WriteFile(s.manualPath, raw, 0o644)
		}
	}
	return nil
}

func displayName(u sleeperUser) string {
	if u.DisplayName != "" {
		return u.DisplayName
	}
	return u.UserID
}

func teamName(u sleeperUser) string {
	if u.Metadata != nil {
		if name := u.Metadata["team_name"]; name != "" {
			return name
		}
	}
	return displayName(u)
}

func loadPlayers(path string, client *sleeperClient) (map[string]sleeperPlayer, error) {
	dbPath := filepath.Join(filepath.Dir(path), "chopper.db")
	if db, err := openDB(dbPath); err == nil {
		defer db.Close()
		var raw string
		var ts int64
		if db.QueryRow(`SELECT v, updated_at FROM kv WHERE k = 'players'`).Scan(&raw, &ts) == nil && time.Since(time.Unix(ts, 0)) < 24*time.Hour {
			var players map[string]sleeperPlayer
			if json.Unmarshal([]byte(raw), &players) == nil && len(players) > 0 {
				return players, nil
			}
		}
	}
	if raw, err := os.ReadFile(path); err == nil {
		info, _ := os.Stat(path)
		if info != nil && time.Since(info.ModTime()) < 24*time.Hour {
			var players map[string]sleeperPlayer
			if err := json.Unmarshal(raw, &players); err == nil && len(players) > 0 {
				if db, err := openDB(dbPath); err == nil {
					_, _ = db.Exec(`INSERT INTO kv(k, v, updated_at) VALUES('players', ?, ?) ON CONFLICT(k) DO UPDATE SET v = excluded.v, updated_at = excluded.updated_at`, string(raw), time.Now().Unix())
					_ = db.Close()
				}
				return players, nil
			}
		}
	}
	var players map[string]sleeperPlayer
	if err := client.get("/players/nfl?active=true", &players); err != nil {
		if raw, readErr := os.ReadFile(path); readErr == nil {
			if json.Unmarshal(raw, &players) == nil && len(players) > 0 {
				return players, nil
			}
		}
		if db, dbErr := openDB(dbPath); dbErr == nil {
			var raw string
			if db.QueryRow(`SELECT v FROM kv WHERE k = 'players'`).Scan(&raw) == nil {
				_ = json.Unmarshal([]byte(raw), &players)
			}
			_ = db.Close()
			if len(players) > 0 {
				return players, nil
			}
		}
		return nil, err
	}
	if raw, err := json.Marshal(players); err == nil {
		_ = os.MkdirAll(filepath.Dir(path), 0o755)
		_ = os.WriteFile(path, raw, 0o644)
		if db, err := openDB(dbPath); err == nil {
			_, _ = db.Exec(`INSERT INTO kv(k, v, updated_at) VALUES('players', ?, ?) ON CONFLICT(k) DO UPDATE SET v = excluded.v, updated_at = excluded.updated_at`, string(raw), time.Now().Unix())
			_ = db.Close()
		}
	}
	return players, nil
}
