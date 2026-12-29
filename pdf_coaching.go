package volleyreport

import (
	"fmt"

	"github.com/johnfercher/maroto/v2/pkg/components/page"
	"github.com/johnfercher/maroto/v2/pkg/components/row"
	"github.com/johnfercher/maroto/v2/pkg/components/text"
	"github.com/johnfercher/maroto/v2/pkg/consts/align"
	"github.com/johnfercher/maroto/v2/pkg/consts/fontstyle"
	"github.com/johnfercher/maroto/v2/pkg/core"
	"github.com/johnfercher/maroto/v2/pkg/props"
)

func coachingColor(signal string) *props.Color {
	switch signal {
	case "Strength signal":
		return &goodCell
	case "Training signal":
		return &badCell
	case "Mixed signal":
		return &neutralCell
	default:
		return nil
	}
}

func playerCoachingRows(player, peers Player) []core.Row {
	widths := []int{100, 170, 170, 220, 340}
	rows := []core.Row{
		tableRow([]int{1000}, []string{"Skill strengths and training review"}, shadeHeader, 5, 8, fontstyle.Bold),
		tableRow(widths, []string{"Skill", "Good / risk", "Peers good / risk", "Observed signal", "Training review"}, shadeHeader, 7, 7, fontstyle.Normal),
	}
	baseline := allSkills(peers)
	for i, skill := range allSkills(player) {
		stats := skill.stats
		signal := coachingSignal(i, stats, baseline[i].stats)
		r := tableRow(widths, []string{skill.name, coachingRates(i, stats), coachingRates(i, baseline[i].stats), signal, coachingReview(i, stats)}, alternatingShade(i+1), 7, 7, fontstyle.Normal)
		for column, stats := range []SkillStats{stats, baseline[i].stats} {
			if label := ungradedLabel(stats); label != "" {
				r.GetColumns()[column+1].Add(text.New(label, props.Text{Size: 5.5, Top: 3.7, Align: align.Center}))
			}
		}
		if color := coachingColor(signal); color != nil {
			r.GetColumns()[3].WithStyle(&props.Cell{BackgroundColor: color})
		}
		rows = append(rows, r)
	}
	return append(rows, row.New(2),
		text.NewAutoRow("Rates use graded contacts only. Peers = pooled named teammates, excluding this player. Signals are descriptive screening rules, not proven ability or training prescriptions.", props.Text{Size: 6.5}), row.New(2),
		semanticTextRow("Signals require 10 graded contacts and 80% coverage on both sides. Strength: good rate at least 10 percentage points higher, risk no higher. Training: risk at least 10 points higher, good no higher. Other large differences = mixed.", props.Text{Size: 6.5}), row.New(2))
}

func coachingDefinitionRows() []core.Row {
	rows := []core.Row{}
	for i, skill := range allSkills(Player{}) {
		rows = append(rows, semanticTextRow(fmt.Sprintf("%s: good = %s; risk = %s.", skill.name, outcomeNames(i, 1), outcomeNames(i, -1)), props.Text{Size: 7}), row.New(1))
	}
	return rows
}

func addPlayerComparisonPages(m core.Maroto, summary *Summary) {
	for _, team := range summary.Teams {
		if len(team.Players) == 0 {
			continue
		}
		rows := []core.Row{
			text.NewAutoRow(team.Name+" | Player skill comparison", props.Text{Size: 14, Style: fontstyle.Bold}),
			text.NewAutoRow(reportPeriod(summary), props.Text{Size: 8}), row.New(3),
		}
		rows = append(rows, reportScopeRows(summary)...)
		rows = append(rows, semanticTextRow("Each skill cell: good% / risk% among graded contacts, with an ungraded count only when present. Higher good and lower risk are favorable. Player order and skill order stay fixed; no overall ranking is assigned.", props.Text{Size: 8}), row.New(3))
		widths := []int{230, 110, 110, 110, 110, 110, 110, 110}
		labels := []string{"Player"}
		for _, skill := range allSkills(Player{}) {
			labels = append(labels, skill.name)
		}
		rows = append(rows, tableRow(widths, labels, shadeHeader, 7, 8, fontstyle.Bold))
		for i, player := range team.Players {
			values := []string{fmt.Sprintf("#%d %s", player.Number, player.Name)}
			height := 5.0
			for skill, stats := range allSkills(player) {
				values = append(values, coachingRates(skill, stats.stats))
				if ungradedLabel(stats.stats) != "" {
					height = 7
				}
			}
			r := tableRow(widths, values, alternatingShade(i+1), height, 7, fontstyle.Normal)
			peers := allSkills(teammateSkills(team, player.Number))
			for skill, stats := range allSkills(player) {
				c := r.GetColumns()[skill+1]
				if label := ungradedLabel(stats.stats); label != "" {
					c.Add(text.New(label, props.Text{Size: 6, Top: 3.7, Align: align.Center}))
				}
				if color := coachingColor(coachingSignal(skill, stats.stats, peers[skill].stats)); color != nil {
					c.WithStyle(&props.Cell{BackgroundColor: color})
				}
			}
			rows = append(rows, r)
		}
		rows = append(rows, row.New(2), text.NewAutoRow("Green = strength signal; red = training signal; grey or uncoloured = mixed, similar or insufficient evidence. Individual pages name each signal and give the screening rules.", props.Text{Size: 7}), row.New(3), semanticTextRow("Good and risk definitions (remaining graded outcomes are intermediate)", props.Text{Size: 9, Style: fontstyle.Bold}), row.New(2))
		rows = append(rows, coachingDefinitionRows()...)
		rows = append(rows, row.New(2), text.NewAutoRow("Compare within a skill. Roles, rotations and opponent difficulty differ. Small samples and incomplete grades limit comparisons; no sampling uncertainty is estimated. See individual pages for peer comparisons and review items.", props.Text{Size: 7}))
		m.AddPages(page.New().Add(rows...))
	}
}
