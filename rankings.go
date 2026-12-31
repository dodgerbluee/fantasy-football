package main

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"
)

type ranking struct {
	ID           string  `json:"id"`
	Rank         int     `json:"rank"`
	Team         string  `json:"team"`
	Name         string  `json:"name"`
	Position     string  `json:"position"`
	Bye          int     `json:"bye"`
	Age          int     `json:"age"`
	SOS          string  `json:"sos"`
	InjuryRisk   string  `json:"injuryRisk"`
	Consensus    float64 `json:"consensus"`
	Proj1        float64 `json:"proj1"`
	Proj3        float64 `json:"proj3"`
	Proj5        float64 `json:"proj5"`
	ADP          string  `json:"adp"`
	Value3D      float64 `json:"value3d"`
	Games        int     `json:"games,omitempty"`
	Floor        float64 `json:"floor,omitempty"`
	Ceiling      float64 `json:"ceiling,omitempty"`
	List         string  `json:"list"`
	SleeperID    string  `json:"sleeperId"`
	LogoURL      string  `json:"logoUrl"`
	HeadshotURL  string  `json:"headshotUrl"`
	Taken        bool    `json:"taken"`
	Manual       bool    `json:"manual"`
	IsKeeper     bool    `json:"isKeeper"`
	PickNo       int     `json:"pickNo,omitempty"`
	Round        int     `json:"round,omitempty"`
	DraftSlot    int     `json:"draftSlot,omitempty"`
	PickedBy     string  `json:"pickedBy,omitempty"`
	PickedByName string  `json:"pickedByName,omitempty"`
	TeamName     string  `json:"fantasyTeam,omitempty"`
}

var teamAliases = map[string]string{
	"JAC": "JAX",
	"LVR": "LV",
	"LA":  "LAR",
}

var espnLogo = map[string]string{
	"ARI": "ari", "ATL": "atl", "BAL": "bal", "BUF": "buf", "CAR": "car",
	"CHI": "chi", "CIN": "cin", "CLE": "cle", "DAL": "dal", "DEN": "den",
	"DET": "det", "GB": "gb", "HOU": "hou", "IND": "ind", "JAC": "jax",
	"JAX": "jax", "KC": "kc", "LAC": "lac", "LAR": "lar", "LV": "lv",
	"LVR": "lv", "MIA": "mia", "MIN": "min", "NE": "ne", "NO": "no",
	"NYG": "nyg", "NYJ": "nyj", "PHI": "phi", "PIT": "pit", "SEA": "sea",
	"SF": "sf", "TB": "tb", "TEN": "ten", "WAS": "wsh",
}

var firstAliases = map[string][]string{
	"cameron":     {"cam"},
	"cam":         {"cameron"},
	"kenneth":     {"kenny"},
	"kenny":       {"kenneth"},
	"nathaniel":   {"tank"},
	"tank":        {"nathaniel"},
	"andres":      {"andy"},
	"andy":        {"andres"},
	"chigoziem":   {"chig"},
	"chig":        {"chigoziem"},
	"gabriel":     {"gabe"},
	"joshua":      {"josh"},
	"jonathan":    {"john", "jon"},
	"michael":     {"mike"},
	"william":     {"will", "bill"},
	"robert":      {"rob", "bobby"},
	"christopher": {"chris"},
	"alexander":   {"alex"},
	"nicholas":    {"nick"},
	"benjamin":    {"ben"},
	"matthew":     {"matt"},
	"anthony":     {"tony"},
	"joseph":      {"joe"},
	"daniel":      {"dan", "danny"},
	"samuel":      {"sam"},
	"thomas":      {"tom", "tommy"},
	"richard":     {"rick", "rich"},
	"deandre":     {"deeandre"},
}

func nflTeam(code string) string {
	code = strings.ToUpper(strings.TrimSpace(code))
	if mapped, ok := teamAliases[code]; ok {
		return mapped
	}
	return code
}

func logoURL(team string) string {
	code := espnLogo[strings.ToUpper(team)]
	if code == "" {
		code = espnLogo[nflTeam(team)]
	}
	if code == "" {
		return ""
	}
	return fmt.Sprintf("https://a.espncdn.com/i/teamlogos/nfl/500/%s.png", code)
}

func headshotURL(sleeperID, position, team string) string {
	if sleeperID == "" {
		return ""
	}
	if position == "DEF" || sleeperID == nflTeam(team) {
		return logoURL(team)
	}
	return fmt.Sprintf("https://sleepercdn.com/content/nfl/players/thumb/%s.jpg", sleeperID)
}

func parseRankings(raw []byte, listID string) ([]ranking, error) {
	r := csv.NewReader(bytes.NewReader(raw))
	r.FieldsPerRecord = -1
	header, err := r.Read()
	if err != nil {
		return nil, err
	}
	idx := map[string]int{}
	for i, h := range header {
		idx[strings.TrimSpace(h)] = i
	}
	col := func(row []string, names ...string) string {
		for _, name := range names {
			if i, ok := idx[name]; ok && i < len(row) {
				return strings.TrimSpace(row[i])
			}
		}
		return ""
	}
	var out []ranking
	for {
		row, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		rank := atoi(col(row, "Rank"))
		team := strings.ToUpper(col(row, "Team"))
		consensus := atof(col(row, "Consensus ProjCons Proj", "Consensus Proj", "Cons Proj"))
		item := ranking{
			ID:         fmt.Sprintf("%s-%d", listID, rank),
			List:       listID,
			Rank:       rank,
			Team:       team,
			Name:       col(row, "Player"),
			Position:   col(row, "Fantsy Position", "Fantasy Position", "Position"),
			Bye:        atoi(col(row, "Bye")),
			Age:        atoi(col(row, "Age")),
			SOS:        col(row, "SOS"),
			InjuryRisk: col(row, "InjuryRisk"),
			Consensus:  consensus,
			Proj1:      atof(col(row, "1yr. Proj")),
			Proj3:      atof(col(row, "3yr. Proj")),
			Proj5:      atof(col(row, "5yr. Proj")),
			ADP:        col(row, "ADP"),
			Value3D:    atof(col(row, "3D Value")),
			Games:      atoi(col(row, "Games")),
			Floor:      atof(col(row, "Floor Proj")),
			Ceiling:    atof(col(row, "CeilingProjCeil Proj", "CeilingProj", "Ceiling Proj")),
			LogoURL:    logoURL(team),
		}
		if item.Proj1 == 0 {
			item.Proj1 = consensus
		}
		out = append(out, item)
	}
	return out, nil
}

func matchPlayers(rankings []ranking, players map[string]sleeperPlayer) []ranking {
	type key struct{ name, team, pos string }
	byNameTeam := map[key]string{}
	byName := map[string][]string{}
	byLastTeamPos := map[key][]string{}

	for id, p := range players {
		name := normalizeName(playerName(p))
		team := nflTeam(p.Team)
		pos := strings.ToUpper(p.Position)
		if name == "" {
			continue
		}
		if team != "" {
			byNameTeam[key{name, team, ""}] = id
			last := lastToken(name)
			byLastTeamPos[key{last, team, pos}] = append(byLastTeamPos[key{last, team, pos}], id)
		}
		byName[name] = append(byName[name], id)
		for _, alias := range aliasNames(name) {
			if alias == name {
				continue
			}
			if team != "" {
				byNameTeam[key{alias, team, ""}] = id
			}
			byName[alias] = append(byName[alias], id)
		}
	}

	out := make([]ranking, len(rankings))
	copy(out, rankings)
	for i, row := range out {
		team := nflTeam(row.Team)
		pos := strings.ToUpper(row.Position)
		var sid string
		if pos == "DEF" && team != "" && team != "UNS" {
			if _, ok := players[team]; ok {
				sid = team
			}
		}
		n := normalizeName(row.Name)
		if sid == "" {
			sid = byNameTeam[key{n, team, ""}]
		}
		if sid == "" {
			for _, alias := range aliasNames(n) {
				if id := byNameTeam[key{alias, team, ""}]; id != "" {
					sid = id
					break
				}
			}
		}
		if sid == "" {
			cands := byName[n]
			if len(cands) == 1 {
				sid = cands[0]
			} else if len(cands) > 1 {
				for _, id := range cands {
					p := players[id]
					if strings.EqualFold(p.Position, pos) || containsFold(p.FantasyPositions, pos) {
						sid = id
						break
					}
				}
			}
		}
		if sid == "" {
			cands := byLastTeamPos[key{lastToken(n), team, pos}]
			if len(cands) == 1 {
				sid = cands[0]
			}
		}
		out[i].SleeperID = sid
		out[i].HeadshotURL = headshotURL(sid, pos, row.Team)
		if out[i].LogoURL == "" {
			out[i].LogoURL = logoURL(row.Team)
		}
	}
	return out
}

func playerName(p sleeperPlayer) string {
	if strings.TrimSpace(p.FullName) != "" {
		return p.FullName
	}
	return strings.TrimSpace(p.FirstName + " " + p.LastName)
}

func aliasNames(name string) []string {
	parts := strings.Fields(name)
	if len(parts) == 0 {
		return nil
	}
	out := []string{name}
	for _, nick := range firstAliases[parts[0]] {
		rest := strings.Join(parts[1:], " ")
		out = append(out, strings.TrimSpace(nick+" "+rest))
	}
	return out
}

func normalizeName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, "st.", "st")
	var b strings.Builder
	for _, r := range s {
		switch {
		case unicode.IsLetter(r) || unicode.IsNumber(r) || r == ' ':
			b.WriteRune(r)
		case r == '-' || r == '\'' || r == '’' || r == '.' || r == '`':
			continue
		}
	}
	fields := strings.Fields(b.String())
	skip := map[string]bool{"jr": true, "sr": true, "ii": true, "iii": true, "iv": true, "v": true}
	kept := fields[:0]
	for _, f := range fields {
		if skip[f] {
			continue
		}
		kept = append(kept, f)
	}
	return strings.Join(kept, " ")
}

func lastToken(name string) string {
	fields := strings.Fields(name)
	if len(fields) == 0 {
		return ""
	}
	return fields[len(fields)-1]
}

func containsFold(items []string, want string) bool {
	for _, item := range items {
		if strings.EqualFold(item, want) {
			return true
		}
	}
	return false
}

func atoi(s string) int {
	s = strings.TrimSpace(strings.ReplaceAll(s, ",", ""))
	n, _ := strconv.Atoi(s)
	return n
}

func atof(s string) float64 {
	s = strings.TrimSpace(strings.ReplaceAll(s, ",", ""))
	n, _ := strconv.ParseFloat(s, 64)
	return n
}

func injuryRate(s string) float64 {
	s = strings.TrimSpace(strings.TrimSuffix(s, "%"))
	v := atof(s)
	if v > 1 {
		v = v / 100
	}
	return clamp(v, 0, 0.85)
}
