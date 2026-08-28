package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type leagueEntry struct {
	ID      string `json:"id"`
	Name    string `json:"name,omitempty"`
	DraftID string `json:"draftId,omitempty"`
	Season  string `json:"season,omitempty"`
}

type settingsFile struct {
	Active  string        `json:"active"`
	Leagues []leagueEntry `json:"leagues"`
}

var leagueIDRe = regexp.MustCompile(`\d{12,}`)

func splitIDs(raw, fallback string) []string {
	seen := map[string]bool{}
	var out []string
	for _, part := range strings.Split(raw, ",") {
		id := parseLeagueID(part)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	if len(out) == 0 {
		if id := parseLeagueID(fallback); id != "" {
			return []string{id}
		}
	}
	return out
}

func parseLeagueID(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if loc := leagueIDRe.FindString(raw); loc != "" {
		return loc
	}
	return ""
}

func (s *store) loadSettings(seed []string, seedDraft string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if rows := s.loadLeaguesDB(); len(rows) > 0 {
		s.leagues = rows
		s.activeLeagueID = s.metaGet("active_league")
		if s.activeLeagueID == "" {
			s.activeLeagueID = s.leagues[0].ID
		}
		return
	}
	if s.settingsPath != "" {
		if raw, err := os.ReadFile(s.settingsPath); err == nil {
			var file settingsFile
			if json.Unmarshal(raw, &file) == nil && len(file.Leagues) > 0 {
				s.leagues = file.Leagues
				s.activeLeagueID = file.Active
				if s.activeLeagueID == "" {
					s.activeLeagueID = s.leagues[0].ID
				}
				_ = s.saveLeaguesDB()
				return
			}
		}
	}
	s.leagues = make([]leagueEntry, 0, len(seed))
	drafts := splitIDs(seedDraft, "")
	for i, id := range seed {
		entry := leagueEntry{ID: id}
		if i < len(drafts) {
			entry.DraftID = drafts[i]
		}
		s.leagues = append(s.leagues, entry)
	}
	if len(s.leagues) > 0 {
		s.activeLeagueID = s.leagues[0].ID
	}
	_ = s.saveLeaguesDB()
}

func (s *store) saveSettingsLocked() error {
	if s.db != nil {
		if err := s.saveLeaguesDB(); err != nil {
			return err
		}
	}
	if s.settingsPath == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.settingsPath), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(settingsFile{Active: s.activeLeagueID, Leagues: s.leagues}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.settingsPath, raw, 0o644)
}

func (s *store) settingsSnapshot() settingsFile {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := settingsFile{Active: s.activeLeagueID, Leagues: append([]leagueEntry{}, s.leagues...)}
	return out
}

func (s *store) activeIDs() (leagueID, draftID string) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.activeIDsLocked()
}

func (s *store) activeIDsLocked() (leagueID, draftID string) {
	for _, row := range s.leagues {
		if row.ID == s.activeLeagueID {
			return row.ID, row.DraftID
		}
	}
	if len(s.leagues) > 0 {
		return s.leagues[0].ID, s.leagues[0].DraftID
	}
	return "", ""
}

func (s *store) rememberLeague(league sleeperLeague, draft sleeperDraft) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := league.LeagueID
	if id == "" {
		return
	}
	updated := false
	for i, row := range s.leagues {
		if row.ID != id {
			continue
		}
		if league.Name != "" {
			s.leagues[i].Name = league.Name
		}
		if league.Season != "" {
			s.leagues[i].Season = league.Season
		}
		if draft.DraftID != "" {
			s.leagues[i].DraftID = draft.DraftID
		}
		updated = true
		break
	}
	if !updated {
		s.leagues = append(s.leagues, leagueEntry{ID: id, Name: league.Name, DraftID: draft.DraftID, Season: league.Season})
	}
	if s.activeLeagueID == "" {
		s.activeLeagueID = id
	}
	_ = s.saveSettingsLocked()
}

func (s *store) addLeague(entry leagueEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, row := range s.leagues {
		if row.ID == entry.ID {
			s.activeLeagueID = entry.ID
			s.fingerprint = ""
			s.mockDraftID = ""
			s.mockBySlot = false
			if entry.Name != "" {
				for i := range s.leagues {
					if s.leagues[i].ID == entry.ID {
						s.leagues[i] = entry
					}
				}
			}
			return s.saveSettingsLocked()
		}
	}
	s.leagues = append(s.leagues, entry)
	s.activeLeagueID = entry.ID
	s.fingerprint = ""
	s.mockDraftID = ""
	s.mockBySlot = false
	return s.saveSettingsLocked()
}

func (s *store) removeLeague(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := make([]leagueEntry, 0, len(s.leagues))
	for _, row := range s.leagues {
		if row.ID != id {
			next = append(next, row)
		}
	}
	if len(next) == 0 {
		return os.ErrInvalid
	}
	s.leagues = next
	if s.activeLeagueID == id {
		s.activeLeagueID = next[0].ID
		s.fingerprint = ""
		s.mockDraftID = ""
		s.mockBySlot = false
	}
	return s.saveSettingsLocked()
}

func (s *store) selectLeague(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, row := range s.leagues {
		if row.ID == id {
			if s.activeLeagueID != id {
				s.fingerprint = ""
			}
			s.activeLeagueID = id
			s.mockDraftID = ""
			s.mockBySlot = false
			_ = s.saveSettingsLocked()
			return true
		}
	}
	return false
}

func (c *sleeperClient) resolveLeague(id string) (leagueEntry, error) {
	var league sleeperLeague
	if err := c.get("/league/"+id, &league); err != nil {
		return leagueEntry{}, err
	}
	entry := leagueEntry{ID: league.LeagueID, Name: league.Name, DraftID: league.DraftID, Season: league.Season}
	if entry.ID == "" {
		entry.ID = id
	}
	if entry.DraftID == "" {
		var drafts []sleeperDraft
		if err := c.get("/league/"+id+"/drafts", &drafts); err == nil && len(drafts) > 0 {
			entry.DraftID = drafts[0].DraftID
		}
	}
	return entry, nil
}

func (s *store) hydrateLeagues(c *sleeperClient) {
	s.mu.RLock()
	rows := append([]leagueEntry{}, s.leagues...)
	s.mu.RUnlock()
	for i, row := range rows {
		if row.Name != "" && row.DraftID != "" {
			continue
		}
		got, err := c.resolveLeague(row.ID)
		if err != nil {
			continue
		}
		if row.DraftID != "" {
			got.DraftID = row.DraftID
		}
		rows[i] = got
	}
	s.mu.Lock()
	s.leagues = rows
	_ = s.saveSettingsLocked()
	s.mu.Unlock()
}
