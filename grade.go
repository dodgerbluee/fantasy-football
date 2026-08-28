package main

import (
	"encoding/json"
	"math"
	"sort"
	"strconv"
	"strings"
)

var defaultSlots = []string{"QB", "QB", "RB", "RB", "WR", "WR", "TE", "FLEX", "FLEX", "FLEX", "DEF", "BN", "BN", "BN", "BN", "BN", "BN"}

type teamPlayer struct {
	Name        string  `json:"name"`
	Position    string  `json:"position"`
	Team        string  `json:"team"`
	LogoURL     string  `json:"logoUrl"`
	HeadshotURL string  `json:"headshotUrl"`
	SleeperID   string  `json:"sleeperId"`
	Slot        string  `json:"slot"`
	Round       int     `json:"round"`
	PickNo      int     `json:"pickNo"`
	IsKeeper    bool    `json:"isKeeper"`
	KeeperRank  int     `json:"keeperRank,omitempty"`
	SeasonRank  int     `json:"seasonRank,omitempty"`
	Talent      float64 `json:"talent"`
}

type teamGrade struct {
	Score         float64  `json:"score"`
	Letter        string   `json:"letter"`
	StarterAvg    float64  `json:"starterAvg"`
	BenchAvg      float64  `json:"benchAvg"`
	EmptyStarters int      `json:"emptyStarters"`
	Notes         []string `json:"notes"`
	Needs         []string `json:"needs"`
	Summary       string   `json:"summary,omitempty"`
	Reason        string   `json:"reason,omitempty"`
	AIScore       float64  `json:"aiScore,omitempty"`
	AILetter      string   `json:"aiLetter,omitempty"`
	AIDelta       float64  `json:"aiDelta,omitempty"`
}

type teamCard struct {
	UserID   string       `json:"userId"`
	Name     string       `json:"name"`
	TeamName string       `json:"teamName"`
	Avatar   string       `json:"avatar"`
	Slot     int          `json:"slot"`
	IsYou    bool         `json:"isYou"`
	Players  []teamPlayer `json:"players"`
	Grade    teamGrade    `json:"grade"`
}

type timelinePoint struct {
	Label    string             `json:"label"`
	Round    int                `json:"round"`
	Complete bool               `json:"complete"`
	Scores   map[string]float64 `json:"scores"`
}

type gradeReport struct {
	Slots     []string        `json:"slots"`
	Format    string          `json:"format,omitempty"`
	RosterMap string          `json:"rosterMap,omitempty"`
	Teams     []teamCard      `json:"teams"`
	Timeline  []timelinePoint `json:"timeline"`
	YouUserID string          `json:"youUserId"`
	Title     string          `json:"title,omitempty"`
	DraftID   string          `json:"draftId,omitempty"`
	Mock      bool            `json:"mock,omitempty"`
	AISource  string          `json:"aiSource,omitempty"`
	AIError   string          `json:"aiError,omitempty"`
}

type resolvedPlayer struct {
	Name        string
	Position    string
	Team        string
	LogoURL     string
	HeadshotURL string
	SleeperID   string
	KeeperRank  int
	SeasonRank  int
	Keeper3D    float64
	Season3D    float64
	Bye         int
	Games       int
	SeasonProj  float64
	Floor       float64
	Ceiling     float64
	Injury      float64
}

func (s *store) slots() []string {
	if len(s.homeLeague.RosterPositions) > 0 {
		return s.homeLeague.RosterPositions
	}
	if len(s.league.RosterPositions) > 0 {
		return s.league.RosterPositions
	}
	return defaultSlots
}

func (s *store) teamCount() int {
	if n := settingsInt(s.draft.Settings, "teams"); n > 0 {
		return n
	}
	if s.league.TotalTeams > 0 {
		return s.league.TotalTeams
	}
	return 10
}

func (s *store) roundCount() int {
	if n := settingsInt(s.draft.Settings, "rounds"); n > 0 {
		return n
	}
	return 17
}

func (s *store) qbSlots() int {
	n := 0
	for _, slot := range s.slots() {
		if strings.EqualFold(slot, "QB") {
			n++
		}
	}
	return n
}

func (s *store) seasonListID() string {
	if s.qbSlots() <= 1 {
		return "season1qb"
	}
	return "season"
}

func (s *store) lookup(sleeperID string) resolvedPlayer {
	out := resolvedPlayer{SleeperID: sleeperID}
	preferSeason := s.seasonListID()
	var altSeason ranking
	var haveAlt bool
	for _, list := range s.lists {
		for _, row := range list.rows {
			if row.SleeperID != sleeperID {
				continue
			}
			if out.Name == "" {
				out.Name = row.Name
				out.Position = row.Position
				out.Team = row.Team
				out.LogoURL = row.LogoURL
				out.HeadshotURL = row.HeadshotURL
			}
			if list.id == "keeper" {
				out.KeeperRank = row.Rank
				out.Keeper3D = row.Value3D
			}
			if list.id == preferSeason {
				out.SeasonRank = row.Rank
				out.Season3D = row.Value3D
				out.Bye = row.Bye
				out.Games = row.Games
				out.SeasonProj = row.Consensus
				if out.SeasonProj == 0 {
					out.SeasonProj = row.Proj1
				}
				out.Floor = row.Floor
				out.Ceiling = row.Ceiling
				out.Injury = injuryRate(row.InjuryRisk)
			} else if list.id == "season" || list.id == "season1qb" {
				altSeason = row
				haveAlt = true
			}
			if out.Bye == 0 && row.Bye > 0 {
				out.Bye = row.Bye
			}
		}
	}
	if out.SeasonRank == 0 && haveAlt {
		out.SeasonRank = altSeason.Rank
		out.Season3D = altSeason.Value3D
		out.Games = altSeason.Games
		out.SeasonProj = altSeason.Consensus
		if out.SeasonProj == 0 {
			out.SeasonProj = altSeason.Proj1
		}
		out.Floor = altSeason.Floor
		out.Ceiling = altSeason.Ceiling
		out.Injury = injuryRate(altSeason.InjuryRisk)
		if out.Bye == 0 {
			out.Bye = altSeason.Bye
		}
	}
	return out
}

func (s *store) resolvePick(p sleeperPick) resolvedPlayer {
	row := s.lookup(p.PlayerID)
	if row.Name == "" && p.Metadata != nil {
		row.Name = strings.TrimSpace(p.Metadata["first_name"] + " " + p.Metadata["last_name"])
		row.Position = p.Metadata["position"]
		row.Team = p.Metadata["team"]
		row.LogoURL = logoURL(row.Team)
		row.HeadshotURL = headshotURL(p.PlayerID, row.Position, row.Team)
	}
	if row.SleeperID == "" {
		row.SleeperID = p.PlayerID
	}
	return row
}

func (s *store) talent(row resolvedPlayer, round int, keeper bool) float64 {
	k := rankScore(row.KeeperRank, 250)
	sea := rankScore(row.SeasonRank, 552)
	var base float64
	switch {
	case k > 0 && sea > 0:
		base = 0.55*k + 0.45*sea
	case k > 0:
		base = k
	default:
		base = sea
	}
	if row.Keeper3D != 0 || row.Season3D != 0 {
		base = 0.65*base + 0.20*clamp(row.Keeper3D, 0, 100) + 0.15*clamp(row.Season3D, 0, 100)
	}
	if keeper && row.KeeperRank > 0 && round > 0 {
		expected := (row.KeeperRank-1)/s.teamCount() + 1
		base += float64(round-expected) * 3.2
	}
	if base < 0 {
		return 0
	}
	return base
}

func (s *store) teamsLocked(picks []sleeperPick) []teamCard {
	byOwner := map[string][]sleeperPick{}
	for _, p := range picks {
		owner := s.ownerID(p)
		if owner == "" {
			continue
		}
		byOwner[owner] = append(byOwner[owner], p)
	}
	slots := s.slots()
	out := make([]teamCard, 0, len(s.users))
	for id, user := range s.users {
		if strings.EqualFold(user.DisplayName, "homelanderai") {
			continue
		}
		owned := byOwner[id]
		sort.Slice(owned, func(i, j int) bool { return owned[i].PickNo < owned[j].PickNo })
		players := make([]resolvedPlayer, 0, len(owned))
		rounds := make([]int, 0, len(owned))
		keepers := make([]bool, 0, len(owned))
		pickNos := make([]int, 0, len(owned))
		for _, p := range owned {
			players = append(players, s.resolvePick(p))
			rounds = append(rounds, p.Round)
			keepers = append(keepers, p.IsKeeper)
			pickNos = append(pickNos, p.PickNo)
		}
		assigned, unused := assignSlots(slots, players, rounds, keepers, pickNos, s)
		done := strings.EqualFold(s.draft.Status, "complete")
		grade := scoreTeam(assigned, unused, slots, done)
		out = append(out, teamCard{
			UserID:   id,
			Name:     displayName(user),
			TeamName: teamName(user),
			Avatar:   userAvatar(user),
			Slot:     s.slotOf(id),
			IsYou:    s.ownerIsYou(id, owned),
			Players:  assigned,
			Grade:    grade,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Slot != out[j].Slot && out[i].Slot > 0 && out[j].Slot > 0 {
			return out[i].Slot < out[j].Slot
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func (s *store) ownerID(p sleeperPick) string {
	if s.mockBySlot {
		if p.DraftSlot > 0 {
			return slotID(p.DraftSlot)
		}
		if p.RosterID > 0 {
			return slotID(p.RosterID)
		}
	}
	return p.PickedBy
}

func (s *store) slotOf(id string) int {
	if strings.HasPrefix(id, "slot:") {
		n, _ := strconv.Atoi(strings.TrimPrefix(id, "slot:"))
		return n
	}
	return s.draft.DraftOrder[id]
}

func (s *store) ownerIsYou(id string, owned []sleeperPick) bool {
	if id == s.youUserID {
		return true
	}
	if slot, ok := s.draft.DraftOrder[s.youUserID]; ok && slotID(slot) == id {
		return true
	}
	for _, p := range owned {
		if p.PickedBy == s.youUserID {
			return true
		}
	}
	return false
}

func slotID(n int) string {
	return "slot:" + strconv.Itoa(n)
}

func assignSlots(slots []string, players []resolvedPlayer, rounds []int, keepers []bool, pickNos []int, s *store) ([]teamPlayer, []teamPlayer) {
	type ranked struct {
		row    resolvedPlayer
		round  int
		keeper bool
		pickNo int
		talent float64
		used   bool
	}
	items := make([]ranked, len(players))
	for i, p := range players {
		items[i] = ranked{row: p, round: rounds[i], keeper: keepers[i], pickNo: pickNos[i], talent: s.talent(p, rounds[i], keepers[i])}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].talent > items[j].talent })
	assigned := make([]teamPlayer, 0, len(slots))
	fits := func(slot, pos string) bool {
		slot = strings.ToUpper(slot)
		pos = strings.ToUpper(pos)
		if slot == "BN" || slot == "IR" || slot == "TAXI" {
			return true
		}
		if slot == "FLEX" {
			return pos == "RB" || pos == "WR" || pos == "TE"
		}
		if slot == "SUPER_FLEX" || slot == "SUPERFLEX" || slot == "Q/W/R/T" {
			return pos == "QB" || pos == "RB" || pos == "WR" || pos == "TE"
		}
		return slot == pos
	}
	for _, slot := range slots {
		best := -1
		for i, item := range items {
			if item.used || !fits(slot, item.row.Position) {
				continue
			}
			if slot == "BN" {
				best = i
				break
			}
			if best < 0 || item.talent > items[best].talent {
				best = i
			}
		}
		if best < 0 {
			assigned = append(assigned, teamPlayer{Slot: slot})
			continue
		}
		items[best].used = true
		p := items[best]
		assigned = append(assigned, teamPlayer{
			Name:        p.row.Name,
			Position:    p.row.Position,
			Team:        p.row.Team,
			LogoURL:     p.row.LogoURL,
			HeadshotURL: p.row.HeadshotURL,
			SleeperID:   p.row.SleeperID,
			Slot:        slot,
			Round:       p.round,
			PickNo:      p.pickNo,
			IsKeeper:    p.keeper,
			KeeperRank:  p.row.KeeperRank,
			SeasonRank:  p.row.SeasonRank,
			Talent:      p.talent,
		})
	}
	var unused []teamPlayer
	for _, item := range items {
		if item.used {
			continue
		}
		unused = append(unused, teamPlayer{
			Name:       item.row.Name,
			Position:   item.row.Position,
			Team:       item.row.Team,
			SleeperID:  item.row.SleeperID,
			Slot:       "UNSLOTTED",
			Round:      item.round,
			IsKeeper:   item.keeper,
			KeeperRank: item.row.KeeperRank,
			SeasonRank: item.row.SeasonRank,
			Talent:     item.talent,
		})
	}
	return assigned, unused
}

type rosterShape struct {
	min      map[string]int
	cap      map[string]int
	starters int
}

func parseRoster(slots []string) rosterShape {
	min := map[string]int{}
	flex, sflex := 0, 0
	starters := 0
	for _, slot := range slots {
		switch strings.ToUpper(slot) {
		case "BN", "IR", "TAXI":
			continue
		case "FLEX":
			flex++
			starters++
		case "SUPER_FLEX", "SUPERFLEX", "Q/W/R/T":
			sflex++
			starters++
		default:
			min[strings.ToUpper(slot)]++
			starters++
		}
	}
	cap := map[string]int{}
	for pos, n := range min {
		cap[pos] = n
	}
	for _, pos := range []string{"RB", "WR", "TE"} {
		cap[pos] += flex + sflex
	}
	cap["QB"] += sflex
	return rosterShape{min: min, cap: cap, starters: starters}
}

func formatKind(slots []string) string {
	qb, sflex := 0, 0
	for _, slot := range slots {
		switch strings.ToUpper(slot) {
		case "QB":
			qb++
		case "SUPER_FLEX", "SUPERFLEX", "Q/W/R/T":
			sflex++
		}
	}
	if sflex > 0 {
		return "Superflex"
	}
	if qb >= 2 {
		return "2QB"
	}
	return "1QB"
}

func rosterMapLabel(slots []string) string {
	counts := map[string]int{}
	order := make([]string, 0, 8)
	for _, slot := range slots {
		u := strings.ToUpper(slot)
		switch u {
		case "BN", "IR", "TAXI":
			continue
		case "SUPER_FLEX", "SUPERFLEX", "Q/W/R/T":
			u = "SUPERFLEX"
		}
		if counts[u] == 0 {
			order = append(order, u)
		}
		counts[u]++
	}
	parts := make([]string, 0, len(order))
	for _, k := range order {
		n := counts[k]
		if k == "SUPERFLEX" {
			if n == 1 {
				parts = append(parts, "SUPERFLEX")
			} else {
				parts = append(parts, strconv.Itoa(n)+"SUPERFLEX")
			}
			continue
		}
		parts = append(parts, strconv.Itoa(n)+k)
	}
	if len(parts) == 0 {
		return "unknown roster"
	}
	return strings.Join(parts, "/")
}

func (s *store) leagueAIContextLocked() string {
	slots := s.slots()
	name := s.league.Name
	if name == "" {
		name = s.homeLeague.Name
	}
	if name == "" {
		name = "This league"
	}
	return name + " is a " + strconv.Itoa(s.teamCount()) + "-team " + formatKind(slots) + " league (" + rosterMapLabel(slots) + ")"
}

func scoreTeam(assigned, unused []teamPlayer, slots []string, draftDone bool) teamGrade {
	shape := parseRoster(slots)
	have := map[string]int{}
	notes := []string{}
	empty := 0
	var skill, bench []float64
	hasDef := false
	for _, p := range assigned {
		if p.Name == "" {
			if p.Slot != "BN" && p.Slot != "IR" && p.Slot != "TAXI" {
				empty++
			}
			continue
		}
		have[p.Position]++
		switch strings.ToUpper(p.Slot) {
		case "BN":
			bench = append(bench, p.Talent)
		case "DEF", "K":
			hasDef = true
		default:
			skill = append(skill, p.Talent)
		}
	}
	for _, p := range unused {
		have[p.Position]++
		bench = append(bench, p.Talent)
	}
	sort.Slice(skill, func(i, j int) bool { return skill[i] > skill[j] })
	sort.Slice(bench, func(i, j int) bool { return bench[i] > bench[j] })
	skillAvg := mean(skill)
	core := skillAvg
	if n := min(5, len(skill)); n > 0 {
		core = 0.62*mean(skill[:n]) + 0.38*skillAvg
	}
	benchN := min(3, len(bench))
	benchAvg := mean(bench[:benchN])
	score := core
	if benchN > 0 {
		score = 0.90*core + 0.10*benchAvg
	}
	if hasDef {
		score += 0.8
	} else if draftDone && shape.min["DEF"] > 0 {
		score -= 1.2
		notes = append(notes, "No DEF — streamable, small ding")
	}

	needs := []string{}
	for _, pos := range []string{"QB", "RB", "WR", "TE"} {
		want := shape.min[pos]
		if want == 0 {
			continue
		}
		got := have[pos]
		if got >= want {
			continue
		}
		n := want - got
		label := pos
		if got == 1 && want > 1 {
			label = "2nd " + pos
		} else if n > 1 {
			label = pos + " x" + strconv.Itoa(n)
		}
		needs = append(needs, label)
		pen := 2.2
		if draftDone {
			pen = 4.5
		}
		if pos == "QB" {
			pen *= 1.35
		}
		score -= pen * float64(n)
	}
	if got, want := have["DEF"], shape.min["DEF"]; want > 0 && got < want {
		needs = append(needs, "DEF")
	}
	// One backup QB is normal. Extra beyond that is a wasted pick.
	if qbCap := shape.cap["QB"]; qbCap > 0 && have["QB"] > qbCap+1 {
		extra := have["QB"] - qbCap - 1
		notes = append(notes, strconv.Itoa(extra)+" extra QB on the bench")
		score -= 2.5 * float64(extra)
	}
	score = clamp(score, 18, 99)
	starterAvg := skillAvg
	g := teamGrade{
		Score:         math.Round(score*10) / 10,
		Letter:        letter(score),
		StarterAvg:    math.Round(starterAvg*10) / 10,
		BenchAvg:      math.Round(benchAvg*10) / 10,
		EmptyStarters: empty,
		Notes:         notes,
		Needs:         needs,
	}
	g.Summary = formulaSummary(assigned, g, have, shape, slots)
	return g
}

func mean(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	sum := 0.0
	for _, x := range xs {
		sum += x
	}
	return sum / float64(len(xs))
}

func formulaSummary(assigned []teamPlayer, grade teamGrade, have map[string]int, shape rosterShape, slots []string) string {
	stars := make([]teamPlayer, 0, 4)
	for _, p := range assigned {
		if p.Name == "" || p.Slot == "BN" || p.Slot == "DEF" || p.Slot == "K" {
			continue
		}
		stars = append(stars, p)
	}
	sort.Slice(stars, func(i, j int) bool { return stars[i].Talent > stars[j].Talent })
	var lead string
	switch {
	case len(stars) >= 2 && stars[0].IsKeeper && stars[0].Round >= 8:
		lead = stars[0].Name + " kept in round " + strconv.Itoa(stars[0].Round) + " is a steal beside " + stars[1].Name + "."
	case len(stars) > 0 && stars[0].IsKeeper && stars[0].Round >= 8:
		lead = stars[0].Name + " kept in round " + strconv.Itoa(stars[0].Round) + " is a steal."
	case len(stars) >= 2:
		lead = stars[0].Name + " and " + stars[1].Name + " headline the starters."
	case len(stars) == 1:
		lead = stars[0].Name + " is the centerpiece so far."
	default:
		lead = "Almost nobody rostered yet."
	}
	holes := headlineNeeds(grade.Needs)
	if len(holes) > 0 {
		return lead + " Still need " + strings.Join(holes, ", ") + "."
	}
	if len(grade.Notes) > 0 {
		return lead + " " + strings.TrimSuffix(grade.Notes[0], ".") + "."
	}
	return lead + " Starters fit the " + formatKind(slots) + " map."
}

func article(letter string) string {
	if strings.HasPrefix(letter, "A") {
		return "an "
	}
	return "a "
}

func headlineNeeds(needs []string) []string {
	out := make([]string, 0, 4)
	for _, need := range uniqueStrings(needs) {
		if need == "DEF" || strings.HasPrefix(need, "FLEX") {
			continue
		}
		out = append(out, need)
	}
	return out
}

func (s *store) gradeReport() gradeReport {
	s.mu.RLock()
	defer s.mu.RUnlock()
	live := s.teamsLocked(s.pickList)
	timeline := s.timelineLocked(live)
	slots := s.slots()
	return gradeReport{
		Slots:     slots,
		Format:    formatKind(slots),
		RosterMap: rosterMapLabel(slots),
		Teams:     live,
		Timeline:  timeline,
		YouUserID: s.youUserID,
		Title:     s.league.Name,
		DraftID:   s.draft.DraftID,
		Mock:      s.mockBySlot,
		AISource:  aiModel(),
	}
}

func (s *store) timelineLocked(_ []teamCard) []timelinePoint {
	teams := s.teamCount()
	rounds := s.roundCount()
	keepersOnly := make([]sleeperPick, 0)
	byRound := map[int][]sleeperPick{}
	for _, p := range s.pickList {
		if p.IsKeeper {
			keepersOnly = append(keepersOnly, p)
		}
		byRound[p.Round] = append(byRound[p.Round], p)
	}
	points := []timelinePoint{{
		Label:    "0",
		Round:    0,
		Complete: true,
		Scores:   scoresByUser(s.teamsLocked(keepersOnly)),
	}}
	var running []sleeperPick
	running = append(running, keepersOnly...)
	seen := map[string]bool{}
	for _, p := range keepersOnly {
		seen[p.PlayerID] = true
	}
	last := 0
	for r := 1; r <= rounds; r++ {
		if countNonEmpty(byRound[r]) > 0 {
			last = r
		}
	}
	for r := 1; r <= rounds; r++ {
		added := 0
		for _, p := range byRound[r] {
			if seen[p.PlayerID] {
				continue
			}
			running = append(running, p)
			seen[p.PlayerID] = true
			added++
		}
		complete := teams > 0 && countNonEmpty(byRound[r]) >= teams
		if added == 0 && r > last {
			break
		}
		label := strconv.Itoa(r)
		if !complete && added > 0 {
			label += "*"
		}
		points = append(points, timelinePoint{
			Label:    label,
			Round:    r,
			Complete: complete,
			Scores:   scoresByUser(s.teamsLocked(running)),
		})
	}
	return points
}

func scoresByUser(teams []teamCard) map[string]float64 {
	out := map[string]float64{}
	for _, t := range teams {
		out[t.UserID] = t.Grade.Score
	}
	return out
}

func countNonEmpty(picks []sleeperPick) int {
	n := 0
	for _, p := range picks {
		if p.PlayerID != "" {
			n++
		}
	}
	return n
}

func rankScore(rank, listSize int) float64 {
	if rank <= 0 || listSize <= 0 {
		return 0
	}
	return 100 * float64(listSize-rank+1) / float64(listSize)
}

func letter(score float64) string {
	switch {
	case score >= 90:
		return "A"
	case score >= 83:
		return "A-"
	case score >= 78:
		return "B+"
	case score >= 72:
		return "B"
	case score >= 67:
		return "B-"
	case score >= 62:
		return "C+"
	case score >= 56:
		return "C"
	case score >= 50:
		return "C-"
	case score >= 44:
		return "D"
	default:
		return "F"
	}
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func settingsInt(m map[string]any, key string) int {
	if m == nil {
		return 0
	}
	switch v := m[key].(type) {
	case float64:
		return int(v)
	case int:
		return v
	case json.Number:
		n, _ := v.Int64()
		return int(n)
	case string:
		return atoi(v)
	default:
		return 0
	}
}

func userAvatar(u sleeperUser) string {
	id := strings.TrimSpace(u.Avatar)
	if id == "" && u.Metadata != nil {
		id = strings.TrimSpace(u.Metadata["avatar"])
	}
	return avatarURL(id)
}

func avatarURL(id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return ""
	}
	if strings.HasPrefix(id, "http://") || strings.HasPrefix(id, "https://") {
		return id
	}
	return "https://sleepercdn.com/avatars/" + id
}
