package main

import (
	"sort"
	"strconv"
	"strings"
)

type pickSuggestion struct {
	Name        string  `json:"name"`
	Position    string  `json:"position"`
	Team        string  `json:"team"`
	LogoURL     string  `json:"logoUrl"`
	HeadshotURL string  `json:"headshotUrl"`
	SleeperID   string  `json:"sleeperId"`
	KeeperRank  int     `json:"keeperRank,omitempty"`
	SeasonRank  int     `json:"seasonRank,omitempty"`
	Score       float64 `json:"score"`
	Reason      string  `json:"reason"`
}

type askResult struct {
	Source      string           `json:"source"`
	For         string           `json:"for"`
	Needs       []string         `json:"needs"`
	Suggestions []pickSuggestion `json:"suggestions"`
	Narrative   string           `json:"narrative"`
}

func (s *store) advise(userID string) askResult {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if userID == "" {
		userID = s.youUserID
	}
	teams := s.teamsLocked(s.pickList)
	var me teamCard
	for _, t := range teams {
		if t.UserID == userID {
			me = t
			break
		}
	}
	if me.UserID == "" {
		for _, t := range teams {
			if t.IsYou {
				me = t
				break
			}
		}
	}
	taken := map[string]bool{}
	for _, p := range s.pickList {
		taken[p.PlayerID] = true
	}
	for sid := range s.manualSleeper {
		taken[sid] = true
	}

	needWeight := map[string]float64{}
	for _, need := range me.Grade.Needs {
		key := strings.Fields(need)[0]
		needWeight[key] = 1.35
		if key == "FLEX" {
			needWeight["RB"] += 0.2
			needWeight["WR"] += 0.2
			needWeight["TE"] += 0.15
		}
	}
	posHave := map[string]int{}
	for _, p := range me.Players {
		if p.Name != "" {
			posHave[p.Position]++
		}
	}
	qbCap := parseRoster(s.slots()).cap["QB"]
	if qbCap <= 0 {
		qbCap = 1
	}

	type cand struct {
		id     string
		score  float64
		reason string
	}
	seen := map[string]bool{}
	var cands []cand
	for _, list := range s.lists {
		for _, row := range list.rows {
			if row.SleeperID == "" || taken[row.SleeperID] || seen[row.SleeperID] {
				continue
			}
			seen[row.SleeperID] = true
			info := s.lookup(row.SleeperID)
			base := s.talent(info, 0, false)
			mult := 1.0
			if w, ok := needWeight[row.Position]; ok {
				mult += w - 1
			}
			if w, ok := needWeight["FLEX"]; ok && (row.Position == "RB" || row.Position == "WR" || row.Position == "TE") {
				mult += (w - 1) * 0.4
			}
			if posHave[row.Position] >= 6 && row.Position != "WR" {
				mult *= 0.62
			}
			if posHave[row.Position] >= 7 {
				mult *= 0.5
			}
			if row.Position == "QB" && posHave["QB"] >= qbCap+1 {
				mult *= 0.55
			}
			if row.Position == "DEF" && posHave["DEF"] >= 1 {
				mult *= 0.35
			}
			if row.Position == "K" {
				mult *= 0.2
			}
			cands = append(cands, cand{
				id:     row.SleeperID,
				score:  base * mult,
				reason: needReason(row.Position, info, me.Grade.Needs, posHave),
			})
		}
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].score > cands[j].score })
	if len(cands) > 3 {
		cands = cands[:3]
	}
	out := make([]pickSuggestion, 0, len(cands))
	for _, c := range cands {
		info := s.lookup(c.id)
		out = append(out, pickSuggestion{
			Name:        info.Name,
			Position:    info.Position,
			Team:        info.Team,
			LogoURL:     info.LogoURL,
			HeadshotURL: info.HeadshotURL,
			SleeperID:   info.SleeperID,
			KeeperRank:  info.KeeperRank,
			SeasonRank:  info.SeasonRank,
			Score:       float64(int(c.score*10)) / 10,
			Reason:      c.reason,
		})
	}
	narrative := "Best available by keeper + 2026 ranks, tilted toward what this roster can actually start."
	if len(me.Grade.Needs) > 0 {
		narrative = "Fill " + strings.Join(me.Grade.Needs, ", ") + " before stockpiling a position you cannot play."
	}
	if len(out) > 0 {
		narrative = "Take " + out[0].Name + ". " + narrative
	}
	if me.Grade.Needs == nil {
		me.Grade.Needs = []string{}
	}
	return askResult{
		Source:      "board",
		For:         me.Name,
		Needs:       me.Grade.Needs,
		Suggestions: out,
		Narrative:   narrative,
	}
}

func needReason(pos string, info resolvedPlayer, needs []string, have map[string]int) string {
	bits := []string{}
	for _, need := range needs {
		if strings.HasPrefix(need, pos) || (need == "FLEX" && (pos == "RB" || pos == "WR" || pos == "TE")) {
			bits = append(bits, "covers "+need)
			break
		}
	}
	if info.KeeperRank > 0 && info.SeasonRank > 0 {
		bits = append(bits, "#"+strconv.Itoa(info.KeeperRank)+" keeper / #"+strconv.Itoa(info.SeasonRank)+" this season")
	} else if info.KeeperRank > 0 {
		bits = append(bits, "#"+strconv.Itoa(info.KeeperRank)+" on the keeper board")
	} else if info.SeasonRank > 0 {
		bits = append(bits, "#"+strconv.Itoa(info.SeasonRank)+" this season")
	}
	if have[pos] == 0 {
		bits = append(bits, "zero "+pos+"s on the roster")
	}
	if len(bits) == 0 {
		return "Best remaining talent that still fits a starter hole."
	}
	return strings.Join(bits, " · ")
}
