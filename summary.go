package volleyreport

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	dvw "github.com/tony2001/godvw"
)

// SkillStats counts contacts independently of their contribution to the score.
type SkillStats struct {
	Total, Errors, Winners, Positive, Perfect, Blocked int
	Efficiency                                         int
	// Evaluations counts =, /, -, !, +, #, and unknown grades, in that order.
	Evaluations [7]int
}

// RallyStats attributes completed rallies to the player who served or received.
type RallyStats struct {
	ServeRallies, Breakpoints, ReceptionRallies, ReceptionWins int
}

// PlayerPeriod contains a player's statistics in one set.
type PlayerPeriod struct {
	Serve, Reception, Attack, Block, Dig, Set, Freeball SkillStats
	Rallies                                             RallyStats
}

// Player contains the statistics displayed in a player or team-total row.
type Player struct {
	Number                                              int
	Name                                                string
	Serve, Reception, Attack, Block, Dig, Set, Freeball SkillStats
	Sets                                                map[int]*PlayerPeriod
	Rallies                                             RallyStats
	Rotations                                           [7]RallyStats
	Starting                                            [6]string
	StartingSetter                                      [6]bool
	SubstitutedFor                                      [6][]int
	Libero                                              bool
}

// Team contains a roster and statistics, including contacts by unknown players.
type Team struct {
	Name             string
	Players          []Player
	Total            Player
	Coach, Assistant string
	SetsWon          string
	Sets             map[int]*TeamPeriod
	Rotations        [7]TeamPeriod
	Phases           [3]SkillStats
}

// Score records the score after a rally in one set.
type Score struct {
	Set, Home, Away int
}

// ChartEvent marks a scoring ace, block kill, or unforced error in the chart.
type ChartEvent struct {
	Set, AfterPoint, Team int
	Kind                  string
}

// Summary separates statistical calculations from PDF rendering.
type Summary struct {
	// SelectedSets records an explicit set filter. Empty includes all sets.
	SelectedSets                 []int
	ReviewActions                []ReviewAction
	Locations                    []LocatedContact
	Distribution                 []Distribution
	RotationPeriods              []RotationPeriod
	Metadata                     dvw.MatchMetadata
	Teams                        [2]Team
	Scores                       []Score
	ChartEvents                  []ChartEvent
	Timeouts                     []Timeout
	Warnings                     []string
	Sets                         []SetInfo
	Referees, City, Arena, Scout string
}

// Analyze calculates basic match statistics. Unknown skills and evaluations
// are rejected; diagnostics about optional fields are retained as warnings.
func Analyze(f *dvw.File) (*Summary, error) {
	if f == nil {
		return nil, errors.New("nil DVW file")
	}
	meta, err := f.MatchMetadata()
	if err != nil {
		return nil, fmt.Errorf("read match metadata: %w", err)
	}
	out := &Summary{Metadata: meta}
	teams := f.Section(dvw.SectionTeams)
	if teams == nil || len(teams.Lines) < 2 {
		return nil, errors.New("missing two team rows")
	}
	rosters := [2]map[int]int{{}, {}}
	for i, section := range []string{dvw.SectionPlayersHome, dvw.SectionPlayersVisiting} {
		cells := strings.Split(teams.Lines[i].Text, ";")
		if len(cells) < 2 {
			return nil, fmt.Errorf("invalid team row %d", i+1)
		}
		out.Teams[i].Name, err = dvw.DecodeDVUTF8(cells[1])
		if err != nil {
			return nil, fmt.Errorf("decode team name in row %d: %w", i+1, err)
		}
		out.Teams[i].Total.Name = "Team total"
		out.Teams[i].Sets = map[int]*TeamPeriod{}
		if len(cells) > 4 {
			out.Teams[i].SetsWon = cells[2]
			out.Teams[i].Coach, err = dvw.DecodeDVUTF8(cells[3])
			if err != nil {
				return nil, fmt.Errorf("decode team coach in row %d: %w", i+1, err)
			}
			out.Teams[i].Assistant, err = dvw.DecodeDVUTF8(cells[4])
			if err != nil {
				return nil, fmt.Errorf("decode team assistant in row %d: %w", i+1, err)
			}
		}
		if roster := f.Section(section); roster != nil {
			for _, line := range roster.Lines {
				cells := strings.Split(line.Text, ";")
				if len(cells) < 11 {
					continue
				}
				number, err := strconv.Atoi(cells[1])
				if err != nil {
					return nil, fmt.Errorf("invalid roster number %q", cells[1])
				}
				last, err := dvw.DecodeDVUTF8(cells[9])
				if err != nil {
					return nil, fmt.Errorf("decode last name for jersey %d: %w", number, err)
				}
				first, err := dvw.DecodeDVUTF8(cells[10])
				if err != nil {
					return nil, fmt.Errorf("decode first name for jersey %d: %w", number, err)
				}
				if _, exists := rosters[i][number]; exists {
					return nil, fmt.Errorf("duplicate jersey %d", number)
				}
				rosters[i][number] = len(out.Teams[i].Players)
				player := Player{Number: number, Name: strings.TrimSpace(first + " " + last)}
				copy(player.Starting[:5], cells[3:8])
				player.Libero = len(cells) > 12 && cells[12] == "L"
				out.Teams[i].Players = append(out.Teams[i].Players, player)
			}
		}
	}
	scout := f.Section(dvw.SectionScout)
	if scout == nil {
		return nil, errors.New("missing scouting section")
	}
	records, err := scout.ScoutRecords()
	if err != nil {
		return nil, err
	}
	options := f.ScoutCodeOptions()
	// Unmatched optional combination metadata does not affect basic statistics.
	options.AttackCombinations, options.SetterCalls = nil, nil
	codes := make([]dvw.ScoutCode, len(records))
	for n, record := range records {
		code, err := dvw.ParseScoutCodeWithOptions(record.Code, options)
		if err != nil {
			return nil, fmt.Errorf("scout row %d: %w", n+1, err)
		}
		codes[n] = code
		if code.Point {
			set, err := strconv.Atoi(record.SetNumber)
			if err != nil || set < 1 {
				return nil, fmt.Errorf("scout row %d: invalid set number", n+1)
			}
			out.Scores = append(out.Scores, Score{set, code.HomeScore, code.VisitingScore})
			continue
		}
		if !code.IsContact() {
			continue
		}
		for _, issue := range code.Issues {
			out.Warnings = append(out.Warnings, fmt.Sprintf("Row %d (%s): %s", n+1, code.Raw, issue.Message))
		}
		if !code.HasKnownSkill() {
			out.Warnings = append(out.Warnings, fmt.Sprintf(
				"Row %d (%s): unsupported skill; contact omitted from skill statistics", n+1, code.Raw,
			))
			continue
		}
		if !code.HasKnownEvaluation() {
			out.Warnings = append(out.Warnings, fmt.Sprintf(
				"Row %d (%s): unsupported evaluation; counted as a neutral contact", n+1, code.Raw,
			))
		}
		if set, err := strconv.Atoi(record.SetNumber); err != nil || set < 1 {
			out.Warnings = append(out.Warnings, fmt.Sprintf(
				"Row %d (%s): missing or invalid set number; included in match totals only", n+1, code.Raw,
			))
		}
		i := 0
		if code.IsTeam(dvw.ScoutTeamVisiting) {
			i = 1
		} else if !code.IsTeam(dvw.ScoutTeamHome) {
			return nil, fmt.Errorf("scout row %d: invalid team", n+1)
		}
		countContact(&out.Teams[i].Total, code)
		if code.UnknownPlayer {
			out.Warnings = append(out.Warnings, fmt.Sprintf("Row %d: unknown player; included in team totals only", n+1))
			continue
		}
		index, ok := rosters[i][code.PlayerNumber]
		if !ok {
			index = len(out.Teams[i].Players)
			rosters[i][code.PlayerNumber] = index
			out.Teams[i].Players = append(out.Teams[i].Players, Player{Number: code.PlayerNumber, Name: "Unlisted player"})
		}
		countContact(&out.Teams[i].Players[index], code)
	}
	for i := range out.Teams {
		slices.SortFunc(out.Teams[i].Players, func(a, b Player) int { return cmp.Compare(a.Number, b.Number) })
	}
	if len(out.Scores) == 0 {
		out.Warnings = append(out.Warnings, "No point records: set scores and score progression unavailable")
	}
	if err := enrichSummary(out, f, records, codes); err != nil {
		return nil, err
	}
	readAnalysisDetails(out, records, codes, f)
	readPlayerReviews(out, records, codes, f)
	return out, nil
}

func countContact(player *Player, code dvw.ScoutCode) {
	var stats *SkillStats
	switch {
	case code.IsSkill(dvw.ScoutSkillServe):
		stats = &player.Serve
	case code.IsSkill(dvw.ScoutSkillReception):
		stats = &player.Reception
	case code.IsSkill(dvw.ScoutSkillAttack):
		stats = &player.Attack
	case code.IsSkill(dvw.ScoutSkillBlock):
		stats = &player.Block
	case code.IsSkill(dvw.ScoutSkillDig):
		stats = &player.Dig
	case code.IsSkill(dvw.ScoutSkillSet):
		stats = &player.Set
	case code.IsSkill(dvw.ScoutSkillFreeball):
		stats = &player.Freeball
	default:
		return
	}
	countSkill(stats, code)
}

func countPeriodContact(period *PlayerPeriod, code dvw.ScoutCode) {
	var stats *SkillStats
	switch {
	case code.IsSkill(dvw.ScoutSkillServe):
		stats = &period.Serve
	case code.IsSkill(dvw.ScoutSkillReception):
		stats = &period.Reception
	case code.IsSkill(dvw.ScoutSkillAttack):
		stats = &period.Attack
	case code.IsSkill(dvw.ScoutSkillBlock):
		stats = &period.Block
	case code.IsSkill(dvw.ScoutSkillDig):
		stats = &period.Dig
	case code.IsSkill(dvw.ScoutSkillSet):
		stats = &period.Set
	case code.IsSkill(dvw.ScoutSkillFreeball):
		stats = &period.Freeball
	default:
		return
	}
	countSkill(stats, code)
}

func countSkill(stats *SkillStats, code dvw.ScoutCode) {
	stats.Total++
	grade := strings.Index("=/-!+#", code.EvaluationCode)
	if len(code.EvaluationCode) != 1 || grade < 0 {
		grade = 6
	}
	stats.Evaluations[grade]++
	if code.IsSkill(dvw.ScoutSkillServe) {
		if code.IsAce() || code.IsPositiveEvaluation() {
			stats.Efficiency++
		}
		if code.IsEvaluationError() || code.IsNegativeEvaluation() {
			stats.Efficiency--
		}
	}
	if code.IsSkill(dvw.ScoutSkillReception) {
		if code.IsPerfectReception() || code.IsPositiveEvaluation() {
			stats.Efficiency++
		}
		if code.IsEvaluationError() || code.IsPoorEvaluation() {
			stats.Efficiency--
		}
	}
	if code.IsSkill(dvw.ScoutSkillDig) || code.IsSkill(dvw.ScoutSkillSet) || code.IsSkill(dvw.ScoutSkillFreeball) {
		if code.IsPositiveEvaluation() || code.EvaluationCode == "#" {
			stats.Positive++
		}
		if code.EvaluationCode == "#" {
			stats.Perfect++
		}
	}
	if code.IsError() {
		stats.Errors++
	}
	if code.IsAce() || code.IsWinningAttack() || code.IsWinningBlock() {
		stats.Winners++
	}
	if code.IsBlockedAttack() {
		stats.Blocked++
	}
	if code.IsSkill(dvw.ScoutSkillReception) {
		if code.IsPositiveReception() {
			stats.Positive++
		}
		if code.IsPerfectReception() {
			stats.Perfect++
		}
	}
	if code.IsSkill(dvw.ScoutSkillBlock) {
		stats.Efficiency = stats.Winners - stats.Errors
	}
}

func percent(n, total int) string {
	if total == 0 {
		return "-"
	}
	return fmt.Sprintf("%.0f%%", 100*float64(n)/float64(total))
}
