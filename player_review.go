package volleyreport

import (
	"math"
	"path"
	"strconv"
	"strings"

	dvw "github.com/tony2001/godvw"
)

// ReviewAction retains source timing and the score after the associated rally.
// A missing point, score correction or score jump leaves the rally unidentified.
type ReviewAction struct {
	Team, Player, Set int
	Skill, Outcome    string
	Home, Away        int
	ScoreKnown        bool
	Video, VideoTime  string
}

func readPlayerReviews(out *Summary, records []dvw.ScoutRecord, codes []dvw.ScoutCode, file *dvw.File) {
	videos := reviewVideoFiles(file)
	currentSet := -1
	previous := Score{}
	var pending []int
	for i, record := range records {
		code := codes[i]
		set, _ := strconv.Atoi(record.SetNumber)
		if set != currentSet {
			pending = nil
			previous, currentSet = Score{}, set
		}
		if code.Point {
			current := Score{Home: code.HomeScore, Away: code.VisitingScore}
			if _, complete := rallyWinner(previous, current); complete {
				for _, index := range pending {
					action := &out.ReviewActions[index]
					action.Home, action.Away, action.ScoreKnown = code.HomeScore, code.VisitingScore, set > 0
				}
			}
			previous = current
			pending = nil
			continue
		}
		if code.IsSkill(dvw.ScoutSkillServe) {
			pending = nil
		}
		if !code.IsContact() || !code.HasKnownSkill() || (!code.IsError() && !code.IsBlockedAttack()) {
			continue
		}
		team, valid := scoutTeamIndex(code)
		if !valid || code.PlayerNumber == 0 {
			continue
		}
		skill := strings.Index("SRABDEF", code.SkillCode)
		grade := strings.Index("=/-!+#", code.EvaluationCode)
		if skill < 0 || grade < 0 || code.EvaluationCode == "" {
			continue
		}
		outcome := outcomeLabel(skill, grade)
		if outcome == "" {
			continue
		}
		timing := ""
		if _, valid := reviewSeconds(record.VideoTime); valid {
			timing = record.VideoTime
		}
		videoNumber, _ := strconv.Atoi(record.VideoFileNumber)
		out.ReviewActions = append(out.ReviewActions, ReviewAction{
			Team: team, Player: code.PlayerNumber, Set: set,
			Skill: allSkills(Player{})[skill].name, Outcome: outcome,
			Video: videos[videoNumber], VideoTime: timing,
		})
		pending = append(pending, len(out.ReviewActions)-1)
	}
}

// Camera keys are zero-based; scouting rows refer to videos starting at one.
func reviewVideoFiles(file *dvw.File) map[int]string {
	videos := map[int]string{}
	if section := file.Section(dvw.SectionVideo); section != nil {
		for _, line := range section.Lines {
			key, value, ok := strings.Cut(line.Text, "=")
			key = strings.TrimSpace(key)
			if !ok || !strings.HasPrefix(key, "Camera") {
				continue
			}
			index, err := strconv.Atoi(strings.TrimPrefix(key, "Camera"))
			if err != nil || index < 0 {
				continue
			}
			value = strings.TrimSpace(value)
			if decoded, err := dvw.DecodeDVUTF8(value); err == nil {
				value = decoded
			}
			filename := path.Base(strings.ReplaceAll(value, `\`, "/"))
			if filename != "." && filename != "/" && filename != "" {
				videos[index+1] = filename
			}
		}
	}
	return videos
}

// Validate once for both ingestion and rendering; timestamps truncate to seconds.
func reviewSeconds(value string) (int64, bool) {
	seconds, err := strconv.ParseFloat(value, 64)
	if err != nil || math.IsNaN(seconds) || math.IsInf(seconds, 0) || seconds < 0 || seconds >= 1e9 {
		return 0, false
	}
	return int64(seconds), true
}
