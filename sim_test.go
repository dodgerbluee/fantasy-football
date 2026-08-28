package main

import (
	"math"
	"testing"
)

func TestCirclePairingsTenTeams(t *testing.T) {
	ids := []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j"}
	rounds := expandPairings(circlePairings(ids), 14)
	if len(rounds) != 14 {
		t.Fatalf("weeks %d", len(rounds))
	}
	for w, games := range rounds {
		if len(games) != 5 {
			t.Fatalf("week %d games %d", w+1, len(games))
		}
		seen := map[string]int{}
		for _, g := range games {
			seen[g[0]]++
			seen[g[1]]++
		}
		if len(seen) != 10 {
			t.Fatalf("week %d teams %d", w+1, len(seen))
		}
	}
}

func TestByeWeekIsZero(t *testing.T) {
	p := simPlayer{season: 170, games: 17, Bye: 7, Team: "SEA", Mult: 1}
	mean, sim, _, _ := weekPoints(p, 7, nil, nil)
	if mean != 0 || sim != 0 {
		t.Fatalf("bye scored %v %v", mean, sim)
	}
}

func TestSEAWeek1FacesNE(t *testing.T) {
	opp, home, ok := nflOpponent("SEA", 1)
	if !ok || opp != "NE" || !home {
		t.Fatalf("SEA W1 got %s home=%v ok=%v", opp, home, ok)
	}
	p := simPlayer{season: 170, games: 17, Team: "SEA", Position: "WR", Mult: 1}
	mean, _, gotOpp, gotHome := weekPoints(p, 1, nil, nil)
	if gotOpp != "NE" || !gotHome {
		t.Fatalf("proj opp %s home=%v", gotOpp, gotHome)
	}
	if mean <= 0 {
		t.Fatalf("expected points, got %v", mean)
	}
	dst := map[string]map[string]float64{"NE": {"WR": 0.80}}
	soft, _, _, _ := weekPoints(p, 1, nil, dst)
	if soft >= mean {
		t.Fatalf("tough DST should cut %v vs %v", soft, mean)
	}
}

func TestStartLineupTwoQBThreeFlex(t *testing.T) {
	players := []simPlayer{
		{SleeperID: "q1", Position: "QB", Sim: 20, Proj: 20},
		{SleeperID: "q2", Position: "QB", Sim: 18, Proj: 18},
		{SleeperID: "q3", Position: "QB", Sim: 17, Proj: 17},
		{SleeperID: "r1", Position: "RB", Sim: 16, Proj: 16},
		{SleeperID: "r2", Position: "RB", Sim: 15, Proj: 15},
		{SleeperID: "r3", Position: "RB", Sim: 14, Proj: 14},
		{SleeperID: "w1", Position: "WR", Sim: 13, Proj: 13},
		{SleeperID: "w2", Position: "WR", Sim: 12, Proj: 12},
		{SleeperID: "t1", Position: "TE", Sim: 8, Proj: 8},
		{SleeperID: "d1", Position: "DEF", Sim: 7, Proj: 7},
	}
	starters, _, sim := startLineup(players, nil)
	if len(starters) != 9 {
		t.Fatalf("starters %d %#v", len(starters), idsOf(starters))
	}
	qb := 0
	for _, p := range starters {
		if p.Position == "QB" {
			qb++
		}
	}
	if qb != 2 {
		t.Fatalf("qb starters %d", qb)
	}
	if math.Abs(sim-123) > 0.1 {
		t.Fatalf("sim total %v starters %#v", sim, idsOf(starters))
	}
}

func idsOf(ps []simPlayer) []string {
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = p.SleeperID + ":" + p.Position
	}
	return out
}

func TestExpectedSeasonHasFourteenWeeks(t *testing.T) {
	teams := []simTeam{
		{userID: "1", name: "A", players: []simPlayer{{SleeperID: "q", Name: "Q", Position: "QB", season: 300, games: 17, Mult: 1}}},
		{userID: "2", name: "B", players: []simPlayer{{SleeperID: "q2", Name: "Q2", Position: "QB", season: 280, games: 17, Mult: 1}}},
	}
	for i := 3; i <= 10; i++ {
		id := string(rune('0' + i))
		if i == 10 {
			id = "10"
		}
		teams = append(teams, simTeam{userID: id, name: id, players: []simPlayer{{SleeperID: id, Name: id, Position: "RB", season: 200, games: 17, Mult: 1}}})
	}
	ids := make([]string, len(teams))
	for i, tm := range teams {
		ids[i] = tm.userID
	}
	one := runSeason(teams, expandPairings(circlePairings(ids), 14), 4, 15, 1, false, nil, nil, nil)
	if len(one.standings) != 10 {
		t.Fatalf("standings %d", len(one.standings))
	}
	if one.champion.UserID == "" || one.last.UserID == "" {
		t.Fatal("missing champ/last")
	}
	if one.champion.UserID == one.last.UserID {
		t.Fatal("champ equals last")
	}
}
