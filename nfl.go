package main

import (
	"encoding/json"
	"strconv"
	"strings"

	_ "embed"
)

//go:embed data/nfl2026.json
var embeddedNFL2026 []byte

type nflMatch struct {
	Opp  string
	Home bool
}

var nflByWeek map[int]map[string]nflMatch

func init() {
	raw := map[string]map[string][]any{}
	if err := json.Unmarshal(embeddedNFL2026, &raw); err != nil {
		return
	}
	nflByWeek = map[int]map[string]nflMatch{}
	for ws, teams := range raw {
		week, _ := strconv.Atoi(ws)
		nflByWeek[week] = map[string]nflMatch{}
		for team, row := range teams {
			if len(row) < 2 {
				continue
			}
			opp, _ := row[0].(string)
			home := false
			switch v := row[1].(type) {
			case float64:
				home = v == 1
			case int:
				home = v == 1
			case json.Number:
				n, _ := v.Float64()
				home = n == 1
			}
			nflByWeek[week][strings.ToUpper(team)] = nflMatch{Opp: strings.ToUpper(opp), Home: home}
		}
	}
}

func nflAbbr(team string) string {
	t := nflTeam(team)
	switch t {
	case "WSH":
		return "WAS"
	case "JAC":
		return "JAX"
	case "LVR":
		return "LV"
	default:
		return t
	}
}

func nflOpponent(team string, week int) (opp string, home bool, ok bool) {
	if week <= 0 || nflByWeek == nil {
		return "", false, false
	}
	row, exists := nflByWeek[week][nflAbbr(team)]
	if !exists || row.Opp == "" {
		return "", false, false
	}
	return row.Opp, row.Home, true
}

func dstMult(dst map[string]map[string]float64, opp, pos string, home bool) float64 {
	m := 1.0
	if dst != nil {
		if row := dst[strings.ToUpper(opp)]; row != nil {
			if v := row[strings.ToUpper(pos)]; v > 0 {
				m = v
			}
		}
	}
	if strings.EqualFold(pos, "DEF") {
		if home {
			m *= 1.02
		} else {
			m *= 0.98
		}
	} else if home {
		m *= 1.03
	} else {
		m *= 0.97
	}
	return m
}
