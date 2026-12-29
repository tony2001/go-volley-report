package volleyreport

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	dvw "github.com/tony2001/godvw"
)

// SetInfo holds recorded set metadata, including partial scores and duration.
type SetInfo struct {
	Number   int
	Score    string
	Duration string
	// DurationEstimated marks a duration inferred from timestamped rally events.
	DurationEstimated bool
	FirstServe        int // -1 means unknown.
}

// Timeout records the calling team and the last recorded score in its set.
type Timeout struct {
	Set, Team, AfterPoint, Home, Away int
}

// TeamPeriod holds skill and rally statistics for a set or rotation.
type TeamPeriod struct {
	Player

	PointsFor, PointsAgainst                            int
	ServeRallies, Breakpoints, ReceiveRallies, Sideouts int
	ReceptionRallies, ReceptionWins                     int
	ChartErrors, ErrorOpportunities                     int
}

type rallyContact struct {
	code      dvw.ScoutCode
	rotation  int
	rotations [2]int
}

func enrichSummary(out *Summary, f *dvw.File, records []dvw.ScoutRecord, codes []dvw.ScoutCode) error {
	var err error
	setInfo := map[int]*SetInfo{}
	if section := f.Section(dvw.SectionSet); section != nil {
		for i, line := range section.Lines {
			cells := strings.Split(line.Text, ";")
			if len(cells) < 6 || strings.EqualFold(cells[0], "false") || cells[4] == "" {
				continue
			}
			setInfo[i+1] = &SetInfo{Number: i + 1, Score: strings.ReplaceAll(cells[4], " ", ""), Duration: cells[5], FirstServe: -1}
		}
	}
	if section := f.Section(dvw.SectionMore); section != nil && len(section.Lines) > 0 {
		cells := strings.Split(section.Lines[0].Text, ";")
		if len(cells) > 4 {
			out.Referees, err = dvw.DecodeDVUTF8(cells[0])
			if err != nil {
				return fmt.Errorf("decode referees: %w", err)
			}
			out.City, err = dvw.DecodeDVUTF8(cells[3])
			if err != nil {
				return fmt.Errorf("decode city: %w", err)
			}
			out.Arena, err = dvw.DecodeDVUTF8(cells[4])
			if err != nil {
				return fmt.Errorf("decode arena: %w", err)
			}
			if len(cells) > 5 {
				out.Scout, err = dvw.DecodeDVUTF8(cells[5])
				if err != nil {
					return fmt.Errorf("decode scout name: %w", err)
				}
			}
		}
	}
	period := func(team, set int) *TeamPeriod {
		if out.Teams[team].Sets[set] == nil {
			out.Teams[team].Sets[set] = &TeamPeriod{}
		}
		return out.Teams[team].Sets[set]
	}
	pending := []rallyContact{}
	currentSet := 0
	pointCount := 0
	previous := Score{}
	setterFound := map[int][2]bool{}
	for i, record := range records {
		code := codes[i]
		set, _ := strconv.Atoi(record.SetNumber)
		if set < 1 {
			continue
		}
		if currentSet != set {
			pending = nil
			previous = Score{}
			currentSet = set
			pointCount = 0
		}
		if set <= 6 && code.Substitution {
			readSubstitution(out, code, set-1)
		}
		if code.Timeout {
			team := 0
			if code.IsTeam(dvw.ScoutTeamVisiting) {
				team = 1
			}
			out.Timeouts = append(out.Timeouts, Timeout{
				Set: set, Team: team, AfterPoint: pointCount, Home: previous.Home, Away: previous.Away,
			})
			continue
		}
		if !code.Point && !code.HasKnownSkill() {
			continue
		}
		if code.HasKnownSkill() && set <= 6 {
			found := setterFound[set]
			for team := range out.Teams {
				if found[team] {
					continue
				}
				lineup, position := record.HomePlayers, record.HomeSetterPosition
				if team == 1 {
					lineup, position = record.VisitingPlayers, record.VisitingSetterPosition
				}
				if number, ok := startingSetter(lineup, position); ok {
					for i := range out.Teams[team].Players {
						p := &out.Teams[team].Players[i]
						if p.Number == number {
							p.StartingSetter[set-1] = true
							found[team] = true
							break
						}
					}
				}
			}
			setterFound[set] = found
		}
		if setInfo[set] == nil {
			setInfo[set] = &SetInfo{Number: set, FirstServe: -1}
		}
		if code.Point {
			pointCount++
			current := Score{Home: code.HomeScore, Away: code.VisitingScore}
			winner, complete := rallyWinner(previous, current)
			previous = current
			if complete {
				completeRally(out, pending, set, winner, period)
				for _, contact := range pending {
					kind := ""
					switch {
					case contact.code.IsAce():
						kind = "ace"
					case contact.code.IsWinningBlock():
						kind = "block"
					case contact.code.IsChartError():
						kind = "error"
					default:
						// Other contacts do not create chart events.
					}
					if kind != "" {
						team := 0
						if contact.code.IsTeam(dvw.ScoutTeamVisiting) {
							team = 1
						}
						out.ChartEvents = append(out.ChartEvents, ChartEvent{
							Set: set, AfterPoint: pointCount - 1, Team: team, Kind: kind,
						})
					}
				}
			} else {
				out.Warnings = append(out.Warnings, fmt.Sprintf("Set %d: score jump; rally metrics omitted for this point", set))
			}
			pending = nil
			continue
		}
		if !code.HasKnownSkill() {
			continue
		}
		team := 0
		if code.IsTeam(dvw.ScoutTeamVisiting) {
			team = 1
		}
		rotations := [2]int{validPosition(record.HomeSetterPosition), validPosition(record.VisitingSetterPosition)}
		rotation := rotations[team]
		countContact(&period(team, set).Player, code)
		if !code.UnknownPlayer {
			if player := findPlayer(out, team, code.PlayerNumber); player != nil {
				countPeriodContact(playerSet(player, set), code)
			}
		}
		if rotation > 0 {
			countContact(&out.Teams[team].Rotations[rotation].Player, code)
		}
		if code.IsSkill(dvw.ScoutSkillServe) {
			if setInfo[set].FirstServe < 0 {
				setInfo[set].FirstServe = team
			}
			pending = nil
		}
		pending = append(pending, rallyContact{code: code, rotation: rotation, rotations: rotations})
	}
	for _, score := range out.Scores {
		if info := setInfo[score.Set]; info != nil {
			info.Score = fmt.Sprintf("%d-%d", score.Home, score.Away)
		}
	}
	inferSetDurations(setInfo, records, codes)
	for _, info := range setInfo {
		out.Sets = append(out.Sets, *info)
	}
	slices.SortFunc(out.Sets, func(a, b SetInfo) int { return cmp.Compare(a.Number, b.Number) })
	slices.SortFunc(out.RotationPeriods, func(a, b RotationPeriod) int {
		return cmp.Or(
			cmp.Compare(a.Team, b.Team),
			cmp.Compare(a.Set, b.Set),
			cmp.Compare(a.Position, b.Position),
		)
	})
	return nil
}

func inferSetDurations(sets map[int]*SetInfo, records []dvw.ScoutRecord, codes []dvw.ScoutCode) {
	type span struct {
		first, last, anchor time.Duration
		count               int
	}
	spans := map[int]*span{}
	videoSpans := map[int]map[string]*span{}
	for i, record := range records {
		if !codes[i].IsContact() && !codes[i].Point {
			continue
		}
		set, _ := strconv.Atoi(record.SetNumber)
		info := sets[set]
		if info == nil || info.Duration != "" {
			continue
		}
		seconds, err := strconv.ParseFloat(record.VideoTime, 64)
		if err == nil && !math.IsNaN(seconds) && !math.IsInf(seconds, 0) && seconds >= 0 && seconds < float64((1<<63-1)/int64(time.Second)) {
			if videoSpans[set] == nil {
				videoSpans[set] = map[string]*span{}
			}
			stamp := time.Duration(seconds * float64(time.Second))
			s := videoSpans[set][record.VideoFileNumber]
			if s == nil {
				videoSpans[set][record.VideoFileNumber] = &span{first: stamp, last: stamp, count: 1}
			} else {
				s.first = min(s.first, stamp)
				s.last = max(s.last, stamp)
				s.count++
			}
		}
		stamp, err := time.Parse("15.04.05", record.Time)
		if err != nil {
			continue
		}
		clock := time.Duration(stamp.Hour())*time.Hour + time.Duration(stamp.Minute())*time.Minute + time.Duration(stamp.Second())*time.Second
		s := spans[set]
		if s == nil {
			spans[set] = &span{first: clock, last: clock, anchor: clock, count: 1}
			continue
		}
		// Contacts can be entered out of timestamp order. Unwrap clocks
		// around the first event, then take the earliest and latest times.
		current := clock
		if clock-s.anchor < -12*time.Hour {
			current += 24 * time.Hour
		} else if clock-s.anchor > 12*time.Hour {
			current -= 24 * time.Hour
		}
		s.first = min(s.first, current)
		s.last = max(s.last, current)
		s.count++
	}
	valid := func(s *span) bool {
		return s != nil && s.count >= 2 && s.last > s.first && s.last-s.first <= 12*time.Hour
	}
	for set, info := range sets {
		if info.Duration != "" {
			continue
		}
		s := spans[set]
		if !valid(s) {
			s = nil
			// Timestamps in different video files have independent origins.
			// Do not subtract them or assume the clips cover a complete set.
			if len(videoSpans[set]) == 1 {
				for _, video := range videoSpans[set] {
					s = video
				}
			}
		}
		if !valid(s) {
			continue
		}
		info.Duration = fmt.Sprintf("%.1f", (s.last - s.first).Minutes())
		info.DurationEstimated = true
	}
}

func findPlayer(out *Summary, team, number int) *Player {
	for i := range out.Teams[team].Players {
		if out.Teams[team].Players[i].Number == number {
			return &out.Teams[team].Players[i]
		}
	}
	return nil
}

func playerSet(player *Player, set int) *PlayerPeriod {
	if player.Sets == nil {
		player.Sets = make(map[int]*PlayerPeriod)
	}
	if player.Sets[set] == nil {
		player.Sets[set] = &PlayerPeriod{}
	}
	return player.Sets[set]
}

func startingSetter(lineup [6]string, position string) (int, bool) {
	p, err := strconv.Atoi(position)
	if err != nil || p < 1 || p > 6 {
		return 0, false
	}
	seen := map[int]bool{}
	numbers := [6]int{}
	for i, value := range lineup {
		n, err := strconv.Atoi(value)
		if err != nil || n <= 0 || seen[n] {
			return 0, false
		}
		seen[n] = true
		numbers[i] = n
	}
	return numbers[p-1], true
}

func readSubstitution(out *Summary, code dvw.ScoutCode, set int) {
	playerOut, playerIn, ok := code.SubstitutionPlayers()
	if !code.Substitution || !ok {
		return
	}
	team := 0
	if code.IsTeam(dvw.ScoutTeamVisiting) {
		team = 1
	} else if !code.IsTeam(dvw.ScoutTeamHome) {
		return
	}
	for i := range out.Teams[team].Players {
		p := &out.Teams[team].Players[i]
		if p.Number != playerIn || p.Libero {
			continue
		}
		// Starters retain their starting position when they re-enter the set.
		if p.Starting[set] != "" && p.Starting[set] != "*" && p.Starting[set] != "." {
			return
		}
		p.Starting[set] = "*"
		if slices.Contains(p.SubstitutedFor[set], playerOut) {
			return
		}
		p.SubstitutedFor[set] = append(p.SubstitutedFor[set], playerOut)
		return
	}
}

func scoutTeamIndex(code dvw.ScoutCode) (int, bool) {
	switch {
	case code.IsTeam(dvw.ScoutTeamHome):
		return 0, true
	case code.IsTeam(dvw.ScoutTeamVisiting):
		return 1, true
	default:
		return 0, false
	}
}

func completeRally(out *Summary, contacts []rallyContact, set, winner int, period func(int, int) *TeamPeriod) {
	server, rotations := rallyServerAndRotations(contacts)
	addRallyResults(out, contacts, set, winner, server, rotations, period)
	addReceptionAndAttackStats(out, contacts, set, winner, period)
}

func rallyServerAndRotations(contacts []rallyContact) (int, [2]int) {
	server := -1
	rotations := [2]int{}
	for _, contact := range contacts {
		contactTeam, validTeam := scoutTeamIndex(contact.code)
		if !validTeam {
			continue
		}
		team := contactTeam
		if rotations[team] == 0 {
			rotations[team] = contact.rotation
		}
		if contact.code.IsSkill(dvw.ScoutSkillServe) && server < 0 {
			server = team
			rotations = contact.rotations
			break
		}
	}
	return server, rotations
}

func addRallyResults(out *Summary, contacts []rallyContact, set, winner, server int, rotations [2]int, period func(int, int) *TeamPeriod) {
	servePlayer := -1
	receptionPlayer := [2]int{-1, -1}
	serveRotation := 0
	receptionRotation := [2]int{}
	serveSeen := false
	receptionSeen := [2]bool{}
	for _, contact := range contacts {
		team, ok := scoutTeamIndex(contact.code)
		if !ok {
			continue
		}
		if contact.code.IsSkill(dvw.ScoutSkillServe) && team == server && !serveSeen {
			serveSeen = true
			if !contact.code.UnknownPlayer {
				servePlayer = contact.code.PlayerNumber
				serveRotation = contact.rotation
			}
		}
		if contact.code.IsSkill(dvw.ScoutSkillReception) && !receptionSeen[team] {
			receptionSeen[team] = true
			if !contact.code.UnknownPlayer {
				receptionPlayer[team] = contact.code.PlayerNumber
				receptionRotation[team] = contact.rotation
			}
		}
	}
	for team := range out.Teams {
		if team == server && servePlayer >= 0 {
			if player := findPlayer(out, team, servePlayer); player != nil {
				recordPlayerRally(player, set, serveRotation, true, winner == team)
			}
		}
		if receptionPlayer[team] >= 0 {
			if player := findPlayer(out, team, receptionPlayer[team]); player != nil {
				recordPlayerRally(player, set, receptionRotation[team], false, winner == team)
			}
		}
		errors, opportunities := 0, 0
		for _, contact := range contacts {
			code := contact.code
			if (team == 0 && !code.IsTeam(dvw.ScoutTeamHome)) ||
				(team == 1 && !code.IsTeam(dvw.ScoutTeamVisiting)) {
				continue
			}
			opportunities = 1
			if code.IsChartError() {
				errors++
			}
		}
		for _, p := range []*TeamPeriod{
			period(team, set),
			&out.Teams[team].Rotations[rotations[team]],
			rotationPeriod(out, team, set, rotations[team]),
		} {
			p.ChartErrors += errors
			p.ErrorOpportunities += opportunities
			if winner == team {
				p.PointsFor++
			} else {
				p.PointsAgainst++
			}
			if server == team {
				p.ServeRallies++
				if winner == team {
					p.Breakpoints++
				}
			}
			if server >= 0 && server != team {
				p.ReceiveRallies++
				if winner == team {
					p.Sideouts++
				}
			}
		}
	}
}

func rotationPeriod(out *Summary, team, set, position int) *TeamPeriod {
	for i := range out.RotationPeriods {
		p := &out.RotationPeriods[i]
		if p.Team == team && p.Set == set && p.Position == position {
			return &p.Stats
		}
	}
	out.RotationPeriods = append(out.RotationPeriods, RotationPeriod{Team: team, Set: set, Position: position})
	return &out.RotationPeriods[len(out.RotationPeriods)-1].Stats
}

func recordPlayerRally(player *Player, set, rotation int, serving, won bool) {
	for _, stats := range []*RallyStats{
		&player.Rallies,
		&player.Rotations[rotation],
		&playerSet(player, set).Rallies,
	} {
		if serving {
			stats.ServeRallies++
			if won {
				stats.Breakpoints++
			}
			continue
		}
		stats.ReceptionRallies++
		if won {
			stats.ReceptionWins++
		}
	}
}

func addReceptionAndAttackStats(out *Summary, contacts []rallyContact, set, winner int, period func(int, int) *TeamPeriod) {
	// Reception quality applies to the receiving team's first attack only.
	reception := [2]dvw.ScoutCode{}
	receptionRecorded := [2]bool{}
	firstAttack := [2]bool{}
	for _, contact := range contacts {
		code := contact.code
		team, validTeam := scoutTeamIndex(code)
		if !validTeam {
			continue
		}
		if code.IsSkill(dvw.ScoutSkillReception) {
			reception[team] = code
			receptionRecorded[team] = true
			for _, p := range []*TeamPeriod{period(team, set), &out.Teams[team].Rotations[contact.rotation]} {
				p.ReceptionRallies++
				if winner == team {
					p.ReceptionWins++
				}
			}
		}
		if !code.IsSkill(dvw.ScoutSkillAttack) {
			continue
		}
		phase := 2
		if !firstAttack[team] {
			switch {
			case reception[team].IsPositiveReception():
				phase = 0
			case reception[team].IsTransitionReception():
				phase = 1
			default:
				// Other receptions retain the transition phase.
			}
		}
		firstAttack[team] = true
		// First attacks after error/overpass receptions are not transition attacks.
		if phase == 2 && receptionRecorded[team] &&
			(reception[team].IsEvaluationError() || reception[team].IsPoorEvaluation()) {
			receptionRecorded[team] = false
			continue
		}
		p := Player{}
		countContact(&p, code)
		addSkill(&out.Teams[team].Phases[phase], p.Attack)
	}
}

func addSkill(dst *SkillStats, src SkillStats) {
	dst.Total += src.Total
	dst.Errors += src.Errors
	dst.Winners += src.Winners
	dst.Positive += src.Positive
	dst.Perfect += src.Perfect
	dst.Blocked += src.Blocked
	dst.Efficiency += src.Efficiency
	for i, n := range src.Evaluations {
		dst.Evaluations[i] += n
	}
}

func addPeriod(dst *TeamPeriod, src TeamPeriod) {
	addSkill(&dst.Serve, src.Serve)
	addSkill(&dst.Reception, src.Reception)
	addSkill(&dst.Attack, src.Attack)
	addSkill(&dst.Block, src.Block)
	addSkill(&dst.Dig, src.Dig)
	addSkill(&dst.Set, src.Set)
	addSkill(&dst.Freeball, src.Freeball)
	dst.PointsFor += src.PointsFor
	dst.PointsAgainst += src.PointsAgainst
	dst.ServeRallies += src.ServeRallies
	dst.Breakpoints += src.Breakpoints
	dst.ReceiveRallies += src.ReceiveRallies
	dst.Sideouts += src.Sideouts
	dst.ReceptionRallies += src.ReceptionRallies
	dst.ReceptionWins += src.ReceptionWins
	dst.ChartErrors += src.ChartErrors
	dst.ErrorOpportunities += src.ErrorOpportunities
}

// A completed rally adds one point; jumps and corrections have no inferred winner.
func rallyWinner(before, after Score) (team int, complete bool) {
	home, away := after.Home-before.Home, after.Away-before.Away
	if home == 1 && away == 0 {
		return 0, true
	}
	if home == 0 && away == 1 {
		return 1, true
	}
	return 0, false
}
