package volleyreport

import (
	"cmp"
	"encoding/json"
	"math"
	"slices"
	"strconv"
	"strings"

	dvw "github.com/tony2001/godvw"
)

// CourtPoint uses the DVW court coordinate plane, with the origin at bottom left.
// Standard coordinates span 0..99; extended positions can lie outside this grid.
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

func readAnalysisDetails(out *Summary, records []dvw.ScoutRecord, codes []dvw.ScoutCode, file *dvw.File) {
	extended := readExtendedCourtLocations(file, len(records))
	type distributionKey struct {
		team, set, setter, rotation, attacker int
		reception, zone, combination          string
	}
	groups := map[distributionKey]*Distribution{}
	var previous dvw.ScoutCode
	receptions := [2]string{}
	attacked := [2]bool{}
	currentSet := 0
	flush := func() {
		previous = dvw.ScoutCode{}
		receptions = [2]string{}
		attacked = [2]bool{}
	}
	for i, record := range records {
		code := codes[i]
		set, _ := strconv.Atoi(record.SetNumber)
		if set < 1 {
			if code.IsContact() {
				previous = dvw.ScoutCode{}
			}
			continue
		}
		if currentSet != set {
			flush()
			currentSet = set
		}
		if code.Point {
			flush()
			continue
		}
		if !code.IsContact() {
			continue
		}
		if !code.HasKnownSkill() {
			previous = dvw.ScoutCode{}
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
		if code.IsSkill(dvw.ScoutSkillServe) || code.IsSkill(dvw.ScoutSkillAttack) {
			start, end := parseCourtPoint(record.StartCoordinate), parseCourtPoint(record.EndCoordinate)
			extraStart, extraEnd := extended[i][0], extended[i][1]
			if start == nil {
				start = extraStart
			}
			if end == nil {
				end = extraEnd
			}
			out.Locations = append(out.Locations, LocatedContact{
				Team: team, Set: set, Player: code.PlayerNumber, Skill: code.SkillCode, Evaluation: code.EvaluationCode,
				StartZone: code.StartZone, EndZone: code.EndZone,
				Start: start, End: end,
			})
		}
		if code.IsSkill(dvw.ScoutSkillReception) {
			receptions[team] = code.EvaluationCode
		}
		if code.IsSkill(dvw.ScoutSkillAttack) {
			setter := 0
			if previous.Team == code.Team && previous.IsSkill(dvw.ScoutSkillSet) {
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
				g = &Distribution{
					Team: team, Set: set, Setter: setter, Rotation: positions[team], Attacker: code.PlayerNumber,
					Reception: reception, Zone: key.zone, Combination: key.combination,
				}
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
			default:
				// Other evaluations count as neutral attempts.
			}
		}
		previous = code
	}
	for _, g := range groups {
		out.Distribution = append(out.Distribution, *g)
	}
	slices.SortFunc(out.Distribution, func(a, b Distribution) int {
		return cmp.Or(
			cmp.Compare(a.Team, b.Team),
			cmp.Compare(a.Set, b.Set),
			cmp.Compare(a.Setter, b.Setter),
			cmp.Compare(a.Rotation, b.Rotation),
			cmp.Compare(a.Attacker, b.Attacker),
			cmp.Compare(a.Reception, b.Reception),
			cmp.Compare(a.Zone, b.Zone),
			cmp.Compare(a.Combination, b.Combination),
		)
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

func readExtendedCourtLocations(file *dvw.File, recordCount int) map[int][2]*CourtPoint {
	locations := map[int][2]*CourtPoint{}
	section := file.Section("3VSCOUTCOORDINATES")
	if section == nil {
		return locations
	}
	for _, line := range section.Lines {
		fields := strings.SplitN(line.Text, ";", 3)
		if len(fields) != 3 || fields[0] != "1" {
			continue
		}
		index, err := strconv.Atoi(fields[1])
		if err != nil || index < 1 || index > recordCount {
			continue
		}
		start, end := extendedCourtPoints(fields[2])
		locations[index-1] = [2]*CourtPoint{start, end}
	}
	return locations
}

// extendedCourtPoints reads metre-based positions from go-vscout's extension.
// These positions can lie outside the standard DVW grid.
func extendedCourtPoints(value string) (*CourtPoint, *CourtPoint) {
	type point struct {
		X, Y *float64
	}
	var extra struct {
		Start, End *point
	}
	if json.Unmarshal([]byte(value), &extra) != nil {
		return nil, nil
	}
	convert := func(p *point) *CourtPoint {
		if p == nil || p.X == nil || p.Y == nil {
			return nil
		}
		x, y := 9.5+*p.X/9*80, 9.5+(18-*p.Y)/18*81
		if math.IsNaN(x) || math.IsNaN(y) || math.IsInf(x, 0) || math.IsInf(y, 0) {
			return nil
		}
		return &CourtPoint{X: x, Y: y}
	}
	return convert(extra.Start), convert(extra.End)
}
