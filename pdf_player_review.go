package volleyreport

import (
	"fmt"

	"github.com/johnfercher/maroto/v2/pkg/components/page"
	"github.com/johnfercher/maroto/v2/pkg/components/row"
	"github.com/johnfercher/maroto/v2/pkg/components/text"
	"github.com/johnfercher/maroto/v2/pkg/consts/fontstyle"
	"github.com/johnfercher/maroto/v2/pkg/core"
	"github.com/johnfercher/maroto/v2/pkg/props"
)

func reviewTime(value string) string {
	whole, valid := reviewSeconds(value)
	if !valid {
		return "-"
	}
	return fmt.Sprintf("%02d:%02d:%02d", whole/3600, whole/60%60, whole%60)
}

func addPlayerReviewPages(m core.Maroto, summary *Summary, teamIndex int, player Player) {
	var actions []ReviewAction
	for _, action := range summary.ReviewActions {
		if action.Team == teamIndex && action.Player == player.Number {
			actions = append(actions, action)
		}
	}
	if len(actions) == 0 {
		return
	}
	const perPage = 30
	for first := 0; first < len(actions); first += perPage {
		rows := []core.Row{
			tableRow([]int{1000}, []string{fmt.Sprintf("%s | #%d %s | Errors and blocked attacks", summary.Teams[teamIndex].Name, player.Number, player.Name)}, shadeHeader, 7, 10, fontstyle.Bold),
			text.NewAutoRow(reportPeriod(summary), props.Text{Size: 7, Top: 1.5, Bottom: .5}), row.New(2),
			text.NewAutoRow(fmt.Sprintf("Review actions: %d. Rally number = home + away points; parentheses show the end score, home-away. Video time is the action's source timestamp. Blocked attacks are listed separately from errors.", len(actions)), props.Text{Size: 8}), row.New(3),
		}
		rows = append(rows, reportScopeRows(summary)...)
		widths := []int{50, 150, 100, 210, 340, 150}
		rows = append(rows, tableRow(widths, []string{"Set", "Rally (end score)", "Skill", "Recorded outcome", "Video filename", "Action time"}, shadeHeader, 8, 8, fontstyle.Bold))
		for i, action := range actions[first:min(first+perPage, len(actions))] {
			score, video := "Unknown", action.Video
			if action.ScoreKnown {
				score = fmt.Sprintf("%d (%d-%d)", action.Home+action.Away, action.Home, action.Away)
			}
			if video == "" {
				video = "-"
			}
			values := []string{numberOrUnknown(action.Set), score, action.Skill, action.Outcome, video, reviewTime(action.VideoTime)}
			rows = append(rows, tableRow(widths, values, alternatingShade(i+1), 0, 8, fontstyle.Normal))
		}
		rows = append(rows, row.New(3), text.NewAutoRow("Multiple actions may belong to one rally. Unknown = no reliable closing point record; score jumps/corrections are not used to invent a rally. Missing video metadata is shown as -. Only explicitly graded errors and blocked attacks are included; other weak outcomes remain in the skill tables.", props.Text{Size: 7}))
		m.AddPages(page.New().Add(rows...))
	}
}
