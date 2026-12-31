package main

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	"math/rand"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	simRegWeeks     = 14
	simPlayoffWeeks = 2
)

type simPlayer struct {
	SleeperID   string  `json:"sleeperId"`
	Name        string  `json:"name"`
	Position    string  `json:"position"`
	Team        string  `json:"team"`
	LogoURL     string  `json:"logoUrl,omitempty"`
	HeadshotURL string  `json:"headshotUrl,omitempty"`
	Bye         int     `json:"bye"`
	Proj        float64 `json:"proj"`
	Sim         float64 `json:"sim"`
	Started     bool    `json:"started"`
	Opp         string  `json:"opp,omitempty"`
	Home        bool    `json:"home,omitempty"`
	Mult        float64 `json:"-"`
	games       int
	season      float64
	floor       float64
	ceiling     float64
	injury      float64
}

type simSide struct {
	UserID   string      `json:"userId"`
	Name     string      `json:"name"`
	TeamName string      `json:"teamName"`
	IsYou    bool        `json:"isYou"`
	Proj     float64     `json:"proj"`
	Sim      float64     `json:"sim"`
	Players  []simPlayer `json:"players"`
}

type simGame struct {
	Week     int     `json:"week"`
	Playoff  bool    `json:"playoff,omitempty"`
	Home     simSide `json:"home"`
	Away     simSide `json:"away"`
	WinnerID string  `json:"winnerId"`
}

type simStanding struct {
	UserID   string  `json:"userId"`
	Name     string  `json:"name"`
	TeamName string  `json:"teamName"`
	IsYou    bool    `json:"isYou"`
	Wins     int     `json:"wins"`
	Losses   int     `json:"losses"`
	Ties     int     `json:"ties"`
	PF       float64 `json:"pf"`
	PA       float64 `json:"pa"`
	Seed     int     `json:"seed"`
	Playoff  bool    `json:"playoff"`
}

type simReviewTeam struct {
	UserID   string  `json:"userId"`
	Name     string  `json:"name"`
	TeamName string  `json:"teamName"`
	IsYou    bool    `json:"isYou"`
	AvgWins  float64 `json:"avgWins"`
	AvgPF    float64 `json:"avgPF"`
	Titles   int     `json:"titles"`
	Lasts    int     `json:"lasts"`
	Playoffs int     `json:"playoffs"`
	TitlePct float64 `json:"titlePct"`
	LastPct  float64 `json:"lastPct"`
}

type simHeadline struct {
	UserID   string  `json:"userId"`
	Name     string  `json:"name"`
	TeamName string  `json:"teamName"`
	Count    int     `json:"count"`
	Rate     float64 `json:"rate"`
}

type simReview struct {
	Runs      int             `json:"runs"`
	Champion  simHeadline     `json:"champion"`
	Last      simHeadline     `json:"last"`
	Teams     []simReviewTeam `json:"teams"`
	Narrative string          `json:"narrative,omitempty"`
}

type simReport struct {
	Weeks        int           `json:"weeks"`
	PlayoffTeams int           `json:"playoffTeams"`
	PlayoffWeek  int           `json:"playoffWeek"`
	Source       string        `json:"source"`
	AISource     string        `json:"aiSource,omitempty"`
	AINote       string        `json:"aiNote,omitempty"`
	Expected     bool          `json:"expected"`
	Schedule     []simGame     `json:"schedule"`
	Standings    []simStanding `json:"standings"`
	Playoffs     []simGame     `json:"playoffs"`
	Champion     simHeadline   `json:"champion"`
	Last         simHeadline   `json:"last"`
	Review       *simReview    `json:"review,omitempty"`
}

type simTeam struct {
	userID   string
	name     string
	teamName string
	isYou    bool
	players  []simPlayer
}

func (s *store) simulateSeason(c *sleeperClient, runs int, overlay bool) simReport {
	s.mu.RLock()
	cards := s.teamsLocked(s.pickList)
	leagueID := s.homeLeague.LeagueID
	if leagueID == "" {
		leagueID = s.league.LeagueID
	}
	settings := s.homeLeague.Settings
	if len(settings) == 0 {
		settings = s.league.Settings
	}
	slots := append([]string{}, s.slots()...)
	leagueCtx := s.leagueAIContextLocked()
	kind := formatKind(slots)
	s.mu.RUnlock()

	playoffN := settingsInt(settings, "playoff_teams")
	if playoffN <= 0 {
		playoffN = 4
	}
	playoffWeek := settingsInt(settings, "playoff_week_start")
	if playoffWeek <= 0 {
		playoffWeek = 15
	}
	regWeeks := playoffWeek - 1
	if regWeeks < 1 {
		regWeeks = simRegWeeks
	}

	teams := make([]simTeam, 0, len(cards))
	for _, card := range cards {
		teams = append(teams, simTeam{
			userID:   card.UserID,
			name:     card.Name,
			teamName: card.TeamName,
			isYou:    card.IsYou,
			players:  s.cardPlayers(card),
		})
	}
	if c != nil && leagueID != "" {
		if rosters, err := fetchRosters(c, leagueID); err == nil {
			applySleeperRosters(s, teams, rosters)
		}
	}

	note := ""
	aiSrc := ""
	dst := map[string]map[string]float64{}
	aiGames := map[string][2]float64{}

	pairings := [][][2]string{}
	if c != nil && leagueID != "" {
		pairings = fetchPairings(c, leagueID, teams, regWeeks)
	}
	if len(pairings) == 0 {
		ids := make([]string, len(teams))
		for i, t := range teams {
			ids[i] = t.userID
		}
		pairings = expandPairings(circlePairings(ids), regWeeks)
	}
	if overlay {
		dst, note, aiSrc = simAIDefense()
		games, more, src := simAIMatchups(teams, pairings, dst, slots, leagueCtx, kind)
		if src != "" {
			aiSrc = src
		}
		if more != "" {
			note = more
		}
		aiGames = games
	}

	run := func(seed int64, noisy bool) seasonResult {
		return runSeason(teams, pairings, playoffN, playoffWeek, seed, noisy, dst, aiGames, slots)
	}

	report := simReport{
		Weeks:        regWeeks,
		PlayoffTeams: playoffN,
		PlayoffWeek:  playoffWeek,
		Source:       "board",
		AISource:     aiSrc,
		AINote:       note,
		Expected:     runs <= 0,
	}
	if runs <= 0 {
		one := run(0, false)
		report.Schedule = one.reg
		report.Standings = one.standings
		report.Playoffs = one.playoffs
		report.Champion = one.champion
		report.Last = one.last
		return report
	}
	if runs == 1 {
		one := run(time.Now().UnixNano(), true)
		report.Schedule = one.reg
		report.Standings = one.standings
		report.Playoffs = one.playoffs
		report.Champion = one.champion
		report.Last = one.last
		return report
	}

	review := &simReview{Runs: runs, Teams: make([]simReviewTeam, 0, len(teams))}
	byID := map[string]*simReviewTeam{}
	for _, t := range teams {
		row := simReviewTeam{UserID: t.userID, Name: t.name, TeamName: t.teamName, IsYou: t.isYou}
		review.Teams = append(review.Teams, row)
		byID[t.userID] = &review.Teams[len(review.Teams)-1]
	}
	var first seasonResult
	titleCount := map[string]int{}
	lastCount := map[string]int{}
	for i := 0; i < runs; i++ {
		one := run(time.Now().UnixNano()+int64(i)*97, true)
		if i == 0 {
			first = one
		}
		titleCount[one.champion.UserID]++
		lastCount[one.last.UserID]++
		for _, st := range one.standings {
			row := byID[st.UserID]
			if row == nil {
				continue
			}
			row.AvgWins += float64(st.Wins)
			row.AvgPF += st.PF
			if st.Playoff {
				row.Playoffs++
			}
		}
		if row := byID[one.champion.UserID]; row != nil {
			row.Titles++
		}
		if row := byID[one.last.UserID]; row != nil {
			row.Lasts++
		}
	}
	n := float64(runs)
	for i := range review.Teams {
		review.Teams[i].AvgWins = round1(review.Teams[i].AvgWins / n)
		review.Teams[i].AvgPF = round1(review.Teams[i].AvgPF / n)
		review.Teams[i].TitlePct = round1(100 * float64(review.Teams[i].Titles) / n)
		review.Teams[i].LastPct = round1(100 * float64(review.Teams[i].Lasts) / n)
	}
	sort.Slice(review.Teams, func(i, j int) bool {
		if review.Teams[i].Titles != review.Teams[j].Titles {
			return review.Teams[i].Titles > review.Teams[j].Titles
		}
		if review.Teams[i].AvgWins != review.Teams[j].AvgWins {
			return review.Teams[i].AvgWins > review.Teams[j].AvgWins
		}
		return review.Teams[i].AvgPF > review.Teams[j].AvgPF
	})
	review.Champion = headlineFromCounts(teams, titleCount, runs)
	review.Last = headlineFromCounts(teams, lastCount, runs)
	if overlay {
		review.Narrative = simAIRecap(review)
	}
	report.Schedule = first.reg
	report.Standings = first.standings
	report.Playoffs = first.playoffs
	report.Champion = first.champion
	report.Last = first.last
	report.Review = review
	return report
}

func (s *store) cardPlayers(card teamCard) []simPlayer {
	out := make([]simPlayer, 0, len(card.Players))
	seen := map[string]bool{}
	for _, p := range card.Players {
		if p.SleeperID == "" || p.Name == "" || seen[p.SleeperID] {
			continue
		}
		seen[p.SleeperID] = true
		out = append(out, s.toSimPlayer(p.SleeperID, p.Name, p.Position, p.Team, p.LogoURL, p.HeadshotURL))
	}
	return out
}

func (s *store) toSimPlayer(id, name, pos, team, logo, shot string) simPlayer {
	info := s.lookup(id)
	if name == "" {
		name = info.Name
	}
	if pos == "" {
		pos = info.Position
	}
	if team == "" {
		team = info.Team
	}
	season := info.SeasonProj
	if season <= 0 {
		season = 40 + info.Season3D
		if strings.EqualFold(pos, "DEF") {
			season = 90 + info.Season3D*0.4
		}
		if strings.EqualFold(pos, "QB") {
			season = 220 + info.Season3D*1.4
		}
	}
	games := info.Games
	if games <= 0 {
		games = 17
	}
	mult := 1.0
	return simPlayer{
		SleeperID:   id,
		Name:        name,
		Position:    strings.ToUpper(pos),
		Team:        team,
		LogoURL:     logo,
		HeadshotURL: shot,
		Bye:         info.Bye,
		Mult:        mult,
		games:       games,
		season:      season,
		floor:       info.Floor,
		ceiling:     info.Ceiling,
		injury:      info.Injury,
	}
}

func applySleeperRosters(s *store, teams []simTeam, rosters []sleeperRoster) {
	byOwner := map[string][]string{}
	for _, r := range rosters {
		if r.OwnerID == "" || len(r.Players) == 0 {
			continue
		}
		byOwner[r.OwnerID] = r.Players
	}
	for i := range teams {
		ids := byOwner[teams[i].userID]
		if len(ids) == 0 {
			continue
		}
		seen := map[string]bool{}
		merged := make([]simPlayer, 0, len(ids))
		for _, id := range ids {
			if id == "" || seen[id] {
				continue
			}
			seen[id] = true
			existing := simPlayer{}
			for _, p := range teams[i].players {
				if p.SleeperID == id {
					existing = p
					break
				}
			}
			if existing.SleeperID != "" {
				merged = append(merged, existing)
				continue
			}
			merged = append(merged, s.toSimPlayer(id, "", "", "", "", ""))
		}
		if len(merged) > 0 {
			teams[i].players = merged
		}
	}
}

func fetchRosters(c *sleeperClient, leagueID string) ([]sleeperRoster, error) {
	var rows []sleeperRoster
	err := c.get("/league/"+leagueID+"/rosters", &rows)
	return rows, err
}

func fetchPairings(c *sleeperClient, leagueID string, teams []simTeam, weeks int) [][][2]string {
	rosterUser := map[int]string{}
	if rows, err := fetchRosters(c, leagueID); err == nil {
		known := map[string]bool{}
		for _, t := range teams {
			known[t.userID] = true
		}
		for _, r := range rows {
			if known[r.OwnerID] {
				rosterUser[r.RosterID] = r.OwnerID
			}
		}
	}
	out := make([][][2]string, weeks)
	var wg sync.WaitGroup
	for w := 1; w <= weeks; w++ {
		wg.Add(1)
		go func(week int) {
			defer wg.Done()
			var rows []sleeperMatchupRow
			if err := c.get(fmt.Sprintf("/league/%s/matchups/%d", leagueID, week), &rows); err != nil {
				return
			}
			groups := map[int][]string{}
			for _, row := range rows {
				uid := rosterUser[row.RosterID]
				if uid == "" || row.MatchupID == 0 {
					continue
				}
				groups[row.MatchupID] = append(groups[row.MatchupID], uid)
			}
			var games [][2]string
			for _, pair := range groups {
				if len(pair) >= 2 {
					games = append(games, [2]string{pair[0], pair[1]})
				}
			}
			sort.Slice(games, func(i, j int) bool { return games[i][0] < games[j][0] })
			out[week-1] = games
		}(w)
	}
	wg.Wait()
	for _, week := range out {
		if len(week) == 0 {
			return nil
		}
	}
	return out
}

func circlePairings(ids []string) [][][2]string {
	teams := append([]string{}, ids...)
	if len(teams)%2 == 1 {
		teams = append(teams, "")
	}
	n := len(teams)
	if n < 2 {
		return nil
	}
	rounds := n - 1
	half := n / 2
	out := make([][][2]string, 0, rounds)
	rot := append([]string{}, teams...)
	for r := 0; r < rounds; r++ {
		var games [][2]string
		for i := 0; i < half; i++ {
			a, b := rot[i], rot[n-1-i]
			if a == "" || b == "" {
				continue
			}
			if r%2 == 0 {
				games = append(games, [2]string{a, b})
			} else {
				games = append(games, [2]string{b, a})
			}
		}
		out = append(out, games)
		last := rot[n-1]
		copy(rot[2:], rot[1:n-1])
		rot[1] = last
	}
	return out
}

func expandPairings(rounds [][][2]string, weeks int) [][][2]string {
	if len(rounds) == 0 || weeks <= 0 {
		return nil
	}
	out := make([][][2]string, 0, weeks)
	for len(out) < weeks {
		out = append(out, rounds[len(out)%len(rounds)])
	}
	return out
}

type seasonResult struct {
	reg       []simGame
	playoffs  []simGame
	standings []simStanding
	champion  simHeadline
	last      simHeadline
}

func runSeason(teams []simTeam, pairings [][][2]string, playoffN, playoffWeek int, seed int64, noisy bool, dst map[string]map[string]float64, aiGames map[string][2]float64, slots []string) seasonResult {
	byID := map[string]*simTeam{}
	for i := range teams {
		byID[teams[i].userID] = &teams[i]
	}
	var rng *rand.Rand
	if noisy {
		rng = rand.New(rand.NewSource(seed))
	}
	stand := map[string]*simStanding{}
	for _, t := range teams {
		stand[t.userID] = &simStanding{
			UserID:   t.userID,
			Name:     t.name,
			TeamName: t.teamName,
			IsYou:    t.isYou,
		}
	}
	reg := make([]simGame, 0, len(pairings)*len(teams)/2)
	for w, games := range pairings {
		week := w + 1
		for _, pair := range games {
			home, away := byID[pair[0]], byID[pair[1]]
			if home == nil || away == nil {
				continue
			}
			g := playGame(*home, *away, week, rng, false, dst, aiGames, slots)
			applyResult(stand, g)
			reg = append(reg, g)
		}
	}
	ranked := standingsList(stand)
	if playoffN > len(ranked) {
		playoffN = len(ranked)
	}
	for i := range ranked {
		ranked[i].Seed = i + 1
		ranked[i].Playoff = i < playoffN
	}
	last := headlineFromStanding(ranked[len(ranked)-1])
	var playoffs []simGame
	champ := headlineFromStanding(ranked[0])
	if playoffN >= 2 {
		semis := []simGame{}
		// 1vN, 2vN-1, ...
		for i := 0; i < playoffN/2; i++ {
			hi := ranked[i]
			lo := ranked[playoffN-1-i]
			h, a := byID[hi.UserID], byID[lo.UserID]
			if h == nil || a == nil {
				continue
			}
			g := playGame(*h, *a, playoffWeek, rng, true, dst, aiGames, slots)
			semis = append(semis, g)
		}
		playoffs = append(playoffs, semis...)
		if len(semis) >= 2 {
			left, right := byID[semis[0].WinnerID], byID[semis[1].WinnerID]
			if left != nil && right != nil {
				final := playGame(*left, *right, playoffWeek+1, rng, true, dst, aiGames, slots)
				playoffs = append(playoffs, final)
				if winner := stand[final.WinnerID]; winner != nil {
					champ = headlineFromStanding(*winner)
				}
			}
		} else if len(semis) == 1 {
			if winner := stand[semis[0].WinnerID]; winner != nil {
				champ = headlineFromStanding(*winner)
			}
		}
	}
	return seasonResult{reg: reg, playoffs: playoffs, standings: ranked, champion: champ, last: last}
}

func playGame(home, away simTeam, week int, rng *rand.Rand, playoff bool, dst map[string]map[string]float64, aiGames map[string][2]float64, slots []string) simGame {
	hs := scoreSide(home, week, rng, dst, slots)
	as := scoreSide(away, week, rng, dst, slots)
	if pts, ok := aiGames[gameKey(week, away.userID, home.userID)]; ok {
		as = scaleSide(as, pts[0])
		hs = scaleSide(hs, pts[1])
	}
	g := simGame{Week: week, Playoff: playoff, Home: hs, Away: as}
	switch {
	case hs.Sim > as.Sim:
		g.WinnerID = hs.UserID
	case as.Sim > hs.Sim:
		g.WinnerID = as.UserID
	default:
		if hs.Proj >= as.Proj {
			g.WinnerID = hs.UserID
		} else {
			g.WinnerID = as.UserID
		}
	}
	return g
}

func scoreSide(team simTeam, week int, rng *rand.Rand, dst map[string]map[string]float64, slots []string) simSide {
	scored := make([]simPlayer, 0, len(team.players))
	for _, p := range team.players {
		mean, sim, opp, home := weekPoints(p, week, rng, dst)
		p.Proj = round1(mean)
		p.Sim = round1(sim)
		p.Opp = opp
		p.Home = home
		scored = append(scored, p)
	}
	starters, proj, sim := startLineup(scored, slots)
	started := map[string]bool{}
	for _, p := range starters {
		started[p.SleeperID] = true
	}
	for i := range scored {
		scored[i].Started = started[scored[i].SleeperID]
	}
	sort.Slice(scored, func(i, j int) bool {
		if scored[i].Started != scored[j].Started {
			return scored[i].Started
		}
		return scored[i].Sim > scored[j].Sim
	})
	return simSide{
		UserID:   team.userID,
		Name:     team.name,
		TeamName: team.teamName,
		IsYou:    team.isYou,
		Proj:     round1(proj),
		Sim:      round1(sim),
		Players:  scored,
	}
}

func weekPoints(p simPlayer, week int, rng *rand.Rand, dst map[string]map[string]float64) (mean, sim float64, opp string, home bool) {
	if p.Bye == week {
		return 0, 0, "", false
	}
	opp, home, ok := nflOpponent(p.Team, week)
	if !ok {
		return 0, 0, "", false
	}
	games := p.games
	if games <= 0 {
		games = 17
	}
	mult := p.Mult
	if mult <= 0 {
		mult = 1
	}
	mean = (p.season / float64(games)) * mult * dstMult(dst, opp, p.Position, home)
	floor := p.floor / float64(games)
	ceil := p.ceiling / float64(games)
	if floor <= 0 {
		floor = mean * 0.55
	}
	if ceil <= 0 {
		ceil = mean * 1.45
	}
	sim = mean
	if rng != nil {
		sd := (ceil - floor) / 4
		if sd < 1.2 {
			sd = 1.2
		}
		sim = mean + rng.NormFloat64()*sd
		if p.injury > 0 && rng.Float64() < p.injury*0.14 {
			sim *= 0.12 + rng.Float64()*0.28
		}
		if sim < 0 {
			sim = 0
		}
		if sim > ceil*1.2 {
			sim = ceil * 1.2
		}
	}
	return mean, sim, opp, home
}

func startLineup(players []simPlayer, slots []string) (starters []simPlayer, proj, sim float64) {
	if len(slots) == 0 {
		slots = []string{"QB", "QB", "RB", "RB", "WR", "WR", "TE", "FLEX", "FLEX", "FLEX", "DEF"}
	}
	line := make([]string, 0, len(slots))
	for _, slot := range slots {
		u := strings.ToUpper(slot)
		if u == "BN" || u == "IR" || u == "TAXI" {
			continue
		}
		line = append(line, u)
	}
	used := map[int]bool{}
	for _, slot := range line {
		best := -1
		bestScore := -1.0
		for i, p := range players {
			if used[i] {
				continue
			}
			if !fitsSlot(p.Position, slot) {
				continue
			}
			if p.Sim > bestScore {
				bestScore = p.Sim
				best = i
			}
		}
		if best < 0 {
			continue
		}
		used[best] = true
		p := players[best]
		p.Started = true
		starters = append(starters, p)
		proj += p.Proj
		sim += p.Sim
	}
	return starters, proj, sim
}

func fitsSlot(pos, slot string) bool {
	pos = strings.ToUpper(pos)
	switch slot {
	case "FLEX":
		return pos == "RB" || pos == "WR" || pos == "TE"
	default:
		return pos == slot
	}
}

func applyResult(stand map[string]*simStanding, g simGame) {
	h, a := stand[g.Home.UserID], stand[g.Away.UserID]
	if h == nil || a == nil {
		return
	}
	h.PF += g.Home.Sim
	h.PA += g.Away.Sim
	a.PF += g.Away.Sim
	a.PA += g.Home.Sim
	switch g.WinnerID {
	case h.UserID:
		h.Wins++
		a.Losses++
	case a.UserID:
		a.Wins++
		h.Losses++
	default:
		h.Ties++
		a.Ties++
	}
}

func standingsList(stand map[string]*simStanding) []simStanding {
	out := make([]simStanding, 0, len(stand))
	for _, row := range stand {
		copy := *row
		copy.PF = round1(copy.PF)
		copy.PA = round1(copy.PA)
		out = append(out, copy)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Wins != out[j].Wins {
			return out[i].Wins > out[j].Wins
		}
		if out[i].Ties != out[j].Ties {
			return out[i].Ties > out[j].Ties
		}
		return out[i].PF > out[j].PF
	})
	return out
}

func headlineFromStanding(st simStanding) simHeadline {
	return simHeadline{UserID: st.UserID, Name: st.Name, TeamName: st.TeamName, Count: 1, Rate: 100}
}

func headlineFromCounts(teams []simTeam, counts map[string]int, runs int) simHeadline {
	bestID := ""
	bestN := -1
	for _, t := range teams {
		n := counts[t.userID]
		if n > bestN {
			bestN = n
			bestID = t.userID
		}
	}
	name, teamName := bestID, ""
	for _, t := range teams {
		if t.userID == bestID {
			name = t.name
			teamName = t.teamName
			break
		}
	}
	rate := 0.0
	if runs > 0 {
		rate = round1(100 * float64(bestN) / float64(runs))
	}
	return simHeadline{UserID: bestID, Name: name, TeamName: teamName, Count: bestN, Rate: rate}
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

func gameKey(week int, awayID, homeID string) string {
	return fmt.Sprintf("%d|%s|%s", week, awayID, homeID)
}

func scaleSide(side simSide, target float64) simSide {
	if target <= 0 {
		return side
	}
	if side.Sim > 0 {
		k := target / side.Sim
		for i := range side.Players {
			if side.Players[i].Started {
				side.Players[i].Sim = round1(side.Players[i].Sim * k)
				side.Players[i].Proj = round1(side.Players[i].Proj * k)
			}
		}
	}
	side.Sim = round1(target)
	side.Proj = round1(target)
	return side
}

func simAIDefense() (map[string]map[string]float64, string, string) {
	prompt := `You are grading 2026 NFL defenses vs fantasy positions, relative to league average.
Return JSON only:
{"note":"one sentence","dst":{"SF":{"QB":0.86,"RB":0.92,"WR":0.88,"TE":0.90,"DEF":1.06}}}
Keys are NFL abbreviations. Values are multipliers for fantasy points scored AGAINST that defense (DEF is fantasy DST points vs that team's offense). 1.0 is average. Range 0.78-1.22. Include all 32 teams.`
	raw, err := completeLLMOpts(prompt, llmOpts{Format: "json", Predict: 900, Timeout: 40 * time.Second, Label: "sim-dst"})
	if err != nil || strings.TrimSpace(raw) == "" {
		log.Printf("sim dst: %v", err)
		return nil, "", ""
	}
	var parsed struct {
		Note string                        `json:"note"`
		Dst  map[string]map[string]float64 `json:"dst"`
	}
	if json.Unmarshal([]byte(extractJSON(raw)), &parsed) != nil {
		log.Printf("sim dst unparsed: %s", truncate(raw, 200))
		return nil, "", aiModel()
	}
	out := map[string]map[string]float64{}
	for team, row := range parsed.Dst {
		clean := map[string]float64{}
		for pos, v := range row {
			clean[strings.ToUpper(pos)] = clamp(v, 0.78, 1.22)
		}
		out[nflAbbr(team)] = clean
	}
	return out, parsed.Note, aiModel()
}

func simAIMatchups(teams []simTeam, pairings [][][2]string, dst map[string]map[string]float64, slots []string, leagueCtx, kind string) (map[string][2]float64, string, string) {
	byID := map[string]*simTeam{}
	for i := range teams {
		byID[teams[i].userID] = &teams[i]
	}
	type gameIn struct {
		W  int           `json:"w"`
		A  string        `json:"a"`
		H  string        `json:"h"`
		AN string        `json:"an"`
		HN string        `json:"hn"`
		AP int           `json:"ap"`
		HP int           `json:"hp"`
		AS []matchupStar `json:"as"`
		HS []matchupStar `json:"hs"`
	}
	games := make([]gameIn, 0, 70)
	for w, weekGames := range pairings {
		week := w + 1
		for _, pair := range weekGames {
			away, home := byID[pair[0]], byID[pair[1]]
			if away == nil || home == nil {
				continue
			}
			as := scoreSide(*away, week, nil, dst, slots)
			hs := scoreSide(*home, week, nil, dst, slots)
			games = append(games, gameIn{
				W: week, A: away.userID, H: home.userID,
				AN: away.name, HN: home.name,
				AP: int(as.Proj + 0.5), HP: int(hs.Proj + 0.5),
				AS: starterStars(as), HS: starterStars(hs),
			})
		}
	}
	payload, _ := json.Marshal(games)
	if kind == "" {
		kind = formatKind(slots)
	}
	if leagueCtx == "" {
		leagueCtx = "This league is a " + kind + " league (" + rosterMapLabel(slots) + ")"
	}
	prompt := leagueCtx + `. Predict each fantasy matchup for this ` + kind + ` league.
Input already has opponent-adjusted priors: player.x is projected points vs that NFL defense (o) this week vs league-average DST.
Adjust for stacks, injuries, this league's starter map (` + rosterMapLabel(slots) + `), and whether the NFL matchup is a shootout or grind. Do not assume 2QB unless format is 2QB or Superflex. Return JSON only:
{"note":"one sentence","games":[{"w":1,"a":"awayUserId","h":"homeUserId","ap":128.4,"hp":133.1}]}
Keep ids identical. Team totals 90-175. Return every game.` + "\n" + string(payload)
	raw, err := completeLLMOpts(prompt, llmOpts{Format: "json", Predict: 2200, Timeout: 70 * time.Second, Label: "sim-matchups"})
	if err != nil || strings.TrimSpace(raw) == "" {
		log.Printf("sim matchups: %v", err)
		return nil, "", ""
	}
	var parsed struct {
		Note  string `json:"note"`
		Games []struct {
			W  int     `json:"w"`
			A  string  `json:"a"`
			H  string  `json:"h"`
			AP float64 `json:"ap"`
			HP float64 `json:"hp"`
		} `json:"games"`
	}
	if json.Unmarshal([]byte(extractJSON(raw)), &parsed) != nil {
		log.Printf("sim matchups unparsed: %s", truncate(raw, 240))
		return nil, "", aiModel()
	}
	out := map[string][2]float64{}
	for _, g := range parsed.Games {
		if g.A == "" || g.H == "" || g.AP <= 0 || g.HP <= 0 {
			continue
		}
		out[gameKey(g.W, g.A, g.H)] = [2]float64{clamp(g.AP, 70, 190), clamp(g.HP, 70, 190)}
	}
	return out, parsed.Note, aiModel()
}

type matchupStar struct {
	Name string `json:"n"`
	Pos  string `json:"p"`
	Opp  string `json:"o"`
	Pts  int    `json:"x"`
}

func starterStars(side simSide) []matchupStar {
	out := make([]matchupStar, 0, 8)
	for _, p := range side.Players {
		if !p.Started {
			continue
		}
		out = append(out, matchupStar{Name: p.Name, Pos: p.Position, Opp: p.Opp, Pts: int(p.Proj + 0.5)})
		if len(out) >= 8 {
			break
		}
	}
	return out
}

func simAIRecap(review *simReview) string {
	if review == nil || len(review.Teams) == 0 {
		return ""
	}
	payload, _ := json.Marshal(map[string]any{
		"runs":      review.Runs,
		"champion":  review.Champion,
		"last":      review.Last,
		"standings": review.Teams,
	})
	prompt := `Summarize this 10-run fantasy season simulation in 2 short sentences. Name the likely champ and the likely last-place team. JSON {"narrative":""} only.` + "\n" + string(payload)
	raw, err := completeLLMOpts(prompt, llmOpts{Format: "json", Predict: 90, Timeout: 14 * time.Second, Label: "sim-recap"})
	if err != nil {
		log.Printf("sim recap: %v", err)
		return ""
	}
	var parsed struct {
		Narrative string `json:"narrative"`
	}
	if json.Unmarshal([]byte(extractJSON(raw)), &parsed) == nil && parsed.Narrative != "" {
		return parsed.Narrative
	}
	return collapseRepeats(truncate(strings.TrimSpace(raw), 280))
}
