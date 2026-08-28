package main

import (
	"database/sql"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

const schema = `
CREATE TABLE IF NOT EXISTS meta (
  k TEXT PRIMARY KEY,
  v TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS leagues (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL DEFAULT '',
  draft_id TEXT NOT NULL DEFAULT '',
  season TEXT NOT NULL DEFAULT '',
  pos INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS mocks (
  id TEXT PRIMARY KEY,
  title TEXT NOT NULL DEFAULT '',
  season TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT '',
  pick_count INTEGER NOT NULL DEFAULT 0,
  you_letter TEXT NOT NULL DEFAULT '',
  you_score REAL NOT NULL DEFAULT 0,
  saved_at INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS kv (
  k TEXT PRIMARY KEY,
  v TEXT NOT NULL,
  updated_at INTEGER NOT NULL
);
`

func openDB(path string) (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)")
	if err != nil {
		return nil, err
	}
	if _, err := db.Exec(schema); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

func (s *store) metaGet(key string) string {
	if s.db == nil {
		return ""
	}
	var v string
	err := s.db.QueryRow(`SELECT v FROM meta WHERE k = ?`, key).Scan(&v)
	if err != nil {
		return ""
	}
	return v
}

func (s *store) metaSet(key, value string) error {
	if s.db == nil {
		return nil
	}
	_, err := s.db.Exec(`INSERT INTO meta(k, v) VALUES(?, ?) ON CONFLICT(k) DO UPDATE SET v = excluded.v`, key, value)
	return err
}

func (s *store) kvGet(key string) (string, time.Time, bool) {
	if s.db == nil {
		return "", time.Time{}, false
	}
	var v string
	var ts int64
	err := s.db.QueryRow(`SELECT v, updated_at FROM kv WHERE k = ?`, key).Scan(&v, &ts)
	if err != nil {
		return "", time.Time{}, false
	}
	return v, time.Unix(ts, 0), true
}

func (s *store) kvSet(key, value string) error {
	if s.db == nil {
		return nil
	}
	_, err := s.db.Exec(
		`INSERT INTO kv(k, v, updated_at) VALUES(?, ?, ?) ON CONFLICT(k) DO UPDATE SET v = excluded.v, updated_at = excluded.updated_at`,
		key, value, time.Now().Unix(),
	)
	return err
}

func (s *store) loadLeaguesDB() []leagueEntry {
	if s.db == nil {
		return nil
	}
	rows, err := s.db.Query(`SELECT id, name, draft_id, season FROM leagues ORDER BY pos, name`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []leagueEntry
	for rows.Next() {
		var row leagueEntry
		if err := rows.Scan(&row.ID, &row.Name, &row.DraftID, &row.Season); err != nil {
			continue
		}
		if row.ID != "" {
			out = append(out, row)
		}
	}
	return out
}

func (s *store) saveLeaguesDB() error {
	if s.db == nil {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM leagues`); err != nil {
		return err
	}
	for i, row := range s.leagues {
		if _, err := tx.Exec(
			`INSERT INTO leagues(id, name, draft_id, season, pos) VALUES(?, ?, ?, ?, ?)`,
			row.ID, row.Name, row.DraftID, row.Season, i,
		); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`INSERT INTO meta(k, v) VALUES('active_league', ?) ON CONFLICT(k) DO UPDATE SET v = excluded.v`, s.activeLeagueID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *store) loadMocksDB() []mockHistoryEntry {
	if s.db == nil {
		return nil
	}
	rows, err := s.db.Query(`SELECT id, title, season, status, pick_count, you_letter, you_score, saved_at FROM mocks ORDER BY saved_at DESC`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []mockHistoryEntry
	for rows.Next() {
		var row mockHistoryEntry
		var ts int64
		if err := rows.Scan(&row.ID, &row.Title, &row.Season, &row.Status, &row.PickCount, &row.YouLetter, &row.YouScore, &ts); err != nil {
			continue
		}
		if ts > 0 {
			row.SavedAt = time.Unix(ts, 0)
		}
		out = append(out, row)
	}
	return out
}

func (s *store) saveMocksDB(rows []mockHistoryEntry) error {
	if s.db == nil {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM mocks`); err != nil {
		return err
	}
	for _, row := range rows {
		if _, err := tx.Exec(
			`INSERT INTO mocks(id, title, season, status, pick_count, you_letter, you_score, saved_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?)`,
			row.ID, row.Title, row.Season, row.Status, row.PickCount, row.YouLetter, row.YouScore, row.SavedAt.Unix(),
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

type sleeperBundle struct {
	League  sleeperLeague  `json:"league"`
	Draft   sleeperDraft   `json:"draft"`
	Users   []sleeperUser  `json:"users"`
	Picks   []sleeperPick  `json:"picks"`
	Updated time.Time      `json:"updated"`
}

func (s *store) saveBundle(leagueID string, league sleeperLeague, draft sleeperDraft, users []sleeperUser, picks []sleeperPick) {
	if leagueID == "" {
		return
	}
	raw, err := json.Marshal(sleeperBundle{League: league, Draft: draft, Users: users, Picks: picks, Updated: time.Now()})
	if err != nil {
		return
	}
	if err := s.kvSet("bundle:"+leagueID, string(raw)); err != nil {
		log.Printf("cache bundle: %v", err)
	}
}

func (s *store) loadBundle(leagueID string) (sleeperBundle, bool) {
	raw, _, ok := s.kvGet("bundle:" + leagueID)
	if !ok || raw == "" {
		return sleeperBundle{}, false
	}
	var b sleeperBundle
	if json.Unmarshal([]byte(raw), &b) != nil {
		return sleeperBundle{}, false
	}
	return b, true
}

func (s *store) migrateJSON() {
	if s.db == nil {
		return
	}
	if len(s.loadLeaguesDB()) == 0 && s.settingsPath != "" {
		if raw, err := os.ReadFile(s.settingsPath); err == nil {
			var file settingsFile
			if json.Unmarshal(raw, &file) == nil && len(file.Leagues) > 0 {
				s.leagues = file.Leagues
				s.activeLeagueID = file.Active
				_ = s.saveLeaguesDB()
				log.Printf("migrated %d leagues from settings.json", len(file.Leagues))
			}
		}
	}
	if len(s.loadMocksDB()) == 0 {
		if path := s.mocksPath(); path != "" {
			if raw, err := os.ReadFile(path); err == nil {
				var file mockHistoryFile
				if json.Unmarshal(raw, &file) == nil && len(file.Mocks) > 0 {
					_ = s.saveMocksDB(file.Mocks)
					log.Printf("migrated %d mocks from mocks.json", len(file.Mocks))
				}
			}
		}
	}
	if _, _, ok := s.kvGet("manual"); !ok && s.manualPath != "" {
		if raw, err := os.ReadFile(s.manualPath); err == nil && len(raw) > 0 {
			_ = s.kvSet("manual", string(raw))
		}
	}
}
