package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const sleeperBase = "https://api.sleeper.app/v1"

type sleeperClient struct {
	http *http.Client
}

func newSleeperClient() *sleeperClient {
	return &sleeperClient{
		http: &http.Client{Timeout: 20 * time.Second},
	}
}

func (c *sleeperClient) get(path string, dest any) error {
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	req, err := http.NewRequest(http.MethodGet, sleeperBase+path+sep+"_="+strconv.FormatInt(time.Now().UnixMilli(), 10), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Cache-Control", "no-cache")
	req.Header.Set("Pragma", "no-cache")
	req.Header.Set("User-Agent", "chopper-board/1.0")
	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return err
	}
	if res.StatusCode >= 300 {
		return fmt.Errorf("sleeper %s: %s", path, res.Status)
	}
	return json.Unmarshal(body, dest)
}

func resolveSleeperUserID(c *sleeperClient, raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return defaultYouUserID
	}
	digits := true
	for _, r := range raw {
		if r < '0' || r > '9' {
			digits = false
			break
		}
	}
	if digits && len(raw) >= 6 {
		return raw
	}
	var user sleeperUser
	if err := c.get("/user/"+raw, &user); err != nil || user.UserID == "" {
		return raw
	}
	return user.UserID
}

type sleeperLeague struct {
	LeagueID        string            `json:"league_id"`
	Name            string            `json:"name"`
	Status          string            `json:"status"`
	Season          string            `json:"season"`
	DraftID         string            `json:"draft_id"`
	Avatar          string            `json:"avatar"`
	TotalTeams      int               `json:"total_rosters"`
	RosterPositions []string          `json:"roster_positions"`
	Metadata        map[string]string `json:"metadata"`
	Settings        map[string]any    `json:"settings"`
}

type sleeperRoster struct {
	RosterID int      `json:"roster_id"`
	OwnerID  string   `json:"owner_id"`
	Players  []string `json:"players"`
}

type sleeperMatchupRow struct {
	RosterID  int `json:"roster_id"`
	MatchupID int `json:"matchup_id"`
}

type sleeperDraft struct {
	DraftID    string         `json:"draft_id"`
	Status     string         `json:"status"`
	Type       string         `json:"type"`
	StartTime  *int64         `json:"start_time"`
	LeagueID   string         `json:"league_id"`
	Season     string         `json:"season"`
	LastPicked any            `json:"last_picked"`
	Settings   map[string]any `json:"settings"`
	Metadata   map[string]any `json:"metadata"`
	DraftOrder map[string]int `json:"draft_order"`
}

type sleeperUser struct {
	UserID      string            `json:"user_id"`
	DisplayName string            `json:"display_name"`
	Avatar      string            `json:"avatar"`
	Metadata    map[string]string `json:"metadata"`
}

type sleeperPick struct {
	PickNo    int               `json:"pick_no"`
	Round     int               `json:"round"`
	DraftSlot int               `json:"draft_slot"`
	PlayerID  string            `json:"player_id"`
	PickedBy  string            `json:"picked_by"`
	RosterID  int               `json:"roster_id"`
	IsKeeper  bool              `json:"is_keeper"`
	Metadata  map[string]string `json:"metadata"`
}

func (p *sleeperPick) UnmarshalJSON(b []byte) error {
	var raw struct {
		PickNo    any            `json:"pick_no"`
		Round     any            `json:"round"`
		DraftSlot any            `json:"draft_slot"`
		PlayerID  any            `json:"player_id"`
		PickedBy  any            `json:"picked_by"`
		RosterID  any            `json:"roster_id"`
		IsKeeper  any            `json:"is_keeper"`
		Metadata  map[string]any `json:"metadata"`
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	if err := dec.Decode(&raw); err != nil {
		return err
	}
	p.PickNo = anyInt(raw.PickNo)
	p.Round = anyInt(raw.Round)
	p.DraftSlot = anyInt(raw.DraftSlot)
	p.PlayerID = anyString(raw.PlayerID)
	p.PickedBy = anyString(raw.PickedBy)
	p.RosterID = anyInt(raw.RosterID)
	p.IsKeeper = anyBool(raw.IsKeeper)
	p.Metadata = stringMap(raw.Metadata)
	if p.PlayerID == "" {
		p.PlayerID = p.Metadata["player_id"]
	}
	return nil
}

func stringMap(m map[string]any) map[string]string {
	if len(m) == 0 {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		if s := anyString(v); s != "" {
			out[k] = s
		}
	}
	return out
}

func anyString(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case float64:
		return strconv.FormatInt(int64(t), 10)
	case json.Number:
		return t.String()
	default:
		return fmt.Sprint(t)
	}
}

func anyInt(v any) int {
	switch t := v.(type) {
	case nil:
		return 0
	case float64:
		return int(t)
	case string:
		n, _ := strconv.Atoi(t)
		return n
	case json.Number:
		n, _ := t.Int64()
		return int(n)
	case int:
		return t
	default:
		return 0
	}
}

func anyBool(v any) bool {
	switch t := v.(type) {
	case bool:
		return t
	case float64:
		return t != 0
	case json.Number:
		n, _ := t.Int64()
		return n != 0
	case string:
		return t == "true" || t == "1"
	default:
		return false
	}
}

type sleeperPlayer struct {
	PlayerID         string   `json:"player_id"`
	FirstName        string   `json:"first_name"`
	LastName         string   `json:"last_name"`
	FullName         string   `json:"full_name"`
	Team             string   `json:"team"`
	Position         string   `json:"position"`
	FantasyPositions []string `json:"fantasy_positions"`
	Status           string   `json:"status"`
	Active           bool     `json:"active"`
}
