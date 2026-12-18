package volleyreport

import (
	"cmp"
	"sort"
	"strconv"

	dvw "github.com/tony2001/godvw"
)

// CourtPoint uses the DVW court coordinate grid, from 0 to 99 on each axis,
// with the origin at the bottom left.
type CourtPoint struct {
	X, Y float64
}

// LocatedContact retains optional locations without inventing missing points.
type LocatedContact struct {
	Team, Set, Player  int
	Skill, Evaluation  string
	StartZone, EndZone string
	Start, End         *CourtPoint
}

// Distribution groups attack choices by their recorded preceding set.
// Setter 0 and Rotation 0 mean unknown. Reception is empty in transition.
type Distribution struct {
	Team, Set, Setter, Rotation, Attacker int
	Reception, Zone, Combination          string
	Attempts, Kills, Errors, Blocked      int
}

// RotationPeriod contains statistics for one team, set, and setter position.
type RotationPeriod struct {
	Team, Set, Position int
	Stats               TeamPeriod
}

func readAnalysisDetails(out *Summary, records []dvw.ScoutRecord, codes []dvw.ScoutCode) {
	type distributionKey struct {
		team, set, setter, rotation, attacker int
		reception, zone, combination          string
	}
	groups := map[distributionKey]*Distribution{}
	rotations := map[[3]int]*RotationPeriod{}
	var previous *dvw.ScoutCode
	receptions := [2]string{}
	attacked := [2]bool{}
	currentSet := 0
	pending := []rallyContact{}
	lastScore := Score{}
	flush := func() {
		previous = nil
		receptions = [2]string{}
		attacked = [2]bool{}
		pending = nil
	}
	for i, record := range records {
		code := codes[i]
		set, _ := strconv.Atoi(record.SetNumber)
		if set < 1 {
			if code.IsContact() {
				previous = nil
			}
			continue
		}
		if currentSet != set {
			flush()
			lastScore = Score{}
			currentSet = set
		}
		if code.Point {
			dh, da := code.HomeScore-lastScore.Home, code.VisitingScore-lastScore.Away
			if (dh == 1 && da == 0) || (dh == 0 && da == 1) {
				server, positions := rallyServerAndRotations(pending)
				winner := 0
				if da == 1 {
					winner = 1
				}
				for team := range out.Teams {
					key := [3]int{team, set, positions[team]}
					p := rotations[key]
					if p == nil {
						p = &RotationPeriod{Team: team, Set: set, Position: positions[team]}
						rotations[key] = p
					}
					if winner == team {
						p.Stats.PointsFor++
					} else {
						p.Stats.PointsAgainst++
					}
					if server == team {
						p.Stats.ServeRallies++
						if winner == team {
							p.Stats.Breakpoints++
						}
					} else if server >= 0 {
						p.Stats.ReceiveRallies++
						if winner == team {
							p.Stats.Sideouts++
						}
					}
				}
			}
			lastScore = Score{Set: set, Home: code.HomeScore, Away: code.VisitingScore}
			flush()
			continue
		}
		if !code.IsContact() {
			continue
		}
		if !code.HasKnownSkill() {
			previous = nil
			continue
		}
		if code.IsSkill(dvw.ScoutSkillServe) {
			flush()
		}
		team, valid := scoutTeamIndex(code)
		if !valid {
			continue
		}
		positions := [2]int{validPosition(record.HomeSetterPosition), validPosition(record.VisitingSetterPosition)}
		pending = append(pending, rallyContact{code: code, rotation: positions[team], rotations: positions})
		if code.IsSkill(dvw.ScoutSkillServe) || code.IsSkill(dvw.ScoutSkillAttack) {
			out.Locations = append(out.Locations, LocatedContact{
				Team: team, Set: set, Player: code.PlayerNumber, Skill: code.SkillCode, Evaluation: code.EvaluationCode,
				StartZone: code.StartZone, EndZone: code.EndZone,
				Start: parseCourtPoint(record.StartCoordinate), End: parseCourtPoint(record.EndCoordinate),
			})
		}
		if code.IsSkill(dvw.ScoutSkillReception) {
			receptions[team] = code.EvaluationCode
		}
		if code.IsSkill(dvw.ScoutSkillAttack) {
			setter := 0
			if previous != nil && previous.Team == code.Team && previous.IsSkill(dvw.ScoutSkillSet) {
				setter = previous.PlayerNumber
			}
			reception := ""
			if !attacked[team] {
				reception = receptions[team]
			}
			attacked[team] = true
			key := distributionKey{team, set, setter, positions[team], code.PlayerNumber, reception, knownCode(code.StartZone), knownCode(code.AttackCode)}
			g := groups[key]
			if g == nil {
				g = &Distribution{Team: team, Set: set, Setter: setter, Rotation: positions[team], Attacker: code.PlayerNumber,
					Reception: reception, Zone: key.zone, Combination: key.combination}
				groups[key] = g
			}
			g.Attempts++
			switch code.EvaluationCode {
			case "#":
				g.Kills++
			case "=":
				g.Errors++
			case "/":
				g.Blocked++
			}
		}
		copy := code
		previous = &copy
	}
	for _, g := range groups {
		out.Distribution = append(out.Distribution, *g)
	}
	sort.Slice(out.Distribution, func(i, j int) bool {
		a, b := out.Distribution[i], out.Distribution[j]
		return cmp.Or(
			cmp.Compare(a.Team, b.Team),
			cmp.Compare(a.Set, b.Set),
			cmp.Compare(a.Setter, b.Setter),
			cmp.Compare(a.Rotation, b.Rotation),
			cmp.Compare(a.Attacker, b.Attacker),
			cmp.Compare(a.Reception, b.Reception),
			cmp.Compare(a.Zone, b.Zone),
			cmp.Compare(a.Combination, b.Combination),
		) < 0
	})
	for _, p := range rotations {
		out.RotationPeriods = append(out.RotationPeriods, *p)
	}
	sort.Slice(out.RotationPeriods, func(i, j int) bool {
		a, b := out.RotationPeriods[i], out.RotationPeriods[j]
		if a.Team != b.Team {
			return a.Team < b.Team
		}
		if a.Set != b.Set {
			return a.Set < b.Set
		}
		return a.Position < b.Position
	})
}

func validPosition(value string) int {
	position, _ := strconv.Atoi(value)
	if position < 1 || position > 6 {
		return 0
	}
	return position
}

func knownCode(value string) string {
	if value == "~" {
		return ""
	}
	return value
}

func parseCourtPoint(value string) *CourtPoint {
	if len(value) != 4 && value != "10000" {
		return nil
	}
	for _, c := range value {
		if c < '0' || c > '9' {
			return nil
		}
	}
	index, _ := strconv.Atoi(value)
	if index < 1 {
		return nil
	}
	index--
	return &CourtPoint{X: float64(index % 100), Y: float64(index / 100)}
}
