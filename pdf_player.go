package volleyreport

import (
	"fmt"
	"strconv"

	pdfimage "github.com/johnfercher/maroto/v2/pkg/components/image"
	"github.com/johnfercher/maroto/v2/pkg/components/page"
	"github.com/johnfercher/maroto/v2/pkg/components/row"
	"github.com/johnfercher/maroto/v2/pkg/components/text"
	"github.com/johnfercher/maroto/v2/pkg/consts/extension"
	"github.com/johnfercher/maroto/v2/pkg/consts/fontstyle"
	"github.com/johnfercher/maroto/v2/pkg/core"
	"github.com/johnfercher/maroto/v2/pkg/props"
)

func addPlayerPages(m core.Maroto, summary *Summary) error {
	addPlayerComparisonPages(m, summary)
	view := courtChartView(summary.Locations)
	locations := map[[2]int][]LocatedContact{}
	for _, contact := range summary.Locations {
		key := [2]int{contact.Team, contact.Player}
		locations[key] = append(locations[key], contact)
	}
	period := reportPeriod(summary)
	for teamIndex, team := range &summary.Teams {
		highlights := teamActionHighlights(team)
		for _, player := range team.Players {
			rows := playerPageRows(team, player, period, highlights[player.Number])
			rows = append(rows, playerCoachingRows(player, teammateSkills(team, player.Number))...)
			rows = append(reportScopeRows(summary), rows...)
			m.AddPages(page.New().Add(rows...))
			if len(summary.Sets) > 0 {
				details := []core.Row{
					tableRow([]int{1000}, []string{fmt.Sprintf("%s | #%d %s | Set and rally details", team.Name, player.Number, player.Name)}, shadeHeader, 7, 10, fontstyle.Bold),
					text.NewAutoRow(period, props.Text{Size: 7, Top: 1.5, Bottom: .5}),
					row.New(2),
				}
				details = append(details, playerSetRows(player, summary.Sets)...)
				details = append(reportScopeRows(summary), details...)
				m.AddPages(page.New().Add(details...))
			}
			addPlayerReviewPages(m, summary, teamIndex, player)
			rows, err := playerDirectionRows(team.Name, player, locations[[2]int{teamIndex, player.Number}], view, period)
			if err != nil {
				return fmt.Errorf("%s #%d directions: %w", team.Name, player.Number, err)
			}
			if len(rows) > 0 {
				rows = append(reportScopeRows(summary), rows...)
				m.AddPages(page.New().Add(rows...))
			}
		}
	}
	return nil
}

func playerDirectionRows(teamName string, player Player, contacts []LocatedContact, view courtView, period string) ([]core.Row, error) {
	var skills [2][]LocatedContact
	var plotted [2]int
	for _, contact := range contacts {
		index := 0
		switch contact.Skill {
		case "S":
		case "A":
			index = 1
		default:
			continue
		}
		skills[index] = append(skills[index], contact)
		if contact.Start != nil || contact.End != nil {
			plotted[index]++
		}
	}
	if plotted[0]+plotted[1] == 0 {
		return nil, nil
	}
	images := make([]core.Col, len(skills))
	coverage := make([]string, len(skills))
	for i, contacts := range skills {
		data, err := courtChartInView(contacts, view)
		if err != nil {
			return nil, err
		}
		images[i] = pdfimage.NewFromBytesCol(500, data, extension.Png, props.Rect{
			Percent: 75, Center: true, JustReferenceWidth: true,
		})
		coverage[i] = locationCoverageText(contacts)
	}
	rows := make([]core.Row, 0, 7)
	rows = append(rows,
		tableRow([]int{1000}, []string{fmt.Sprintf("%s  |  #%d %s - Directions", teamName, player.Number, player.Name)}, shadeHeader, 7, 10, fontstyle.Bold),
		text.NewAutoRow(period, props.Text{Size: 7, Top: 1.5, Bottom: .5}),
		row.New(2),
		tableRow([]int{500, 500}, []string{"Serve", "Attack"}, shadeHeader, 6, 9, fontstyle.Bold),
		tableRow([]int{500, 500}, coverage, shadePlain, 7, 7, fontstyle.Normal),
		row.New(145).Add(images...),
	)
	return append(rows, courtDirectionLegendRows()...), nil
}

func playerDetailRows(player Player, teamTotal Player) []core.Row {
	rows := []core.Row{
		tableRow([]int{1000}, []string{"Observed rates: player and team baseline"}, shadeHeader, 5, 8, fontstyle.Normal),
	}
	rateWidths := []int{125, 125, 125, 125, 125, 125, 125, 125}
	rows = append(rows,
		tableRow(rateWidths, []string{"Ace%", "Serve err%", "Rec pos%", "Rec perfect%", "Attack kill%", "Attack err%", "Block kill%", "Block err%"}, shadeHeader, 5, 6.8, fontstyle.Normal),
		tableRow(rateWidths, playerRateValues(player, "P "), shadePlain, 5, 7, fontstyle.Normal),
		tableRow(rateWidths, playerRateValues(teamTotal, "T "), shadeAlternate, 5, 7, fontstyle.Normal),
		row.New(2),
		text.NewAutoRow("P = player; T = team including this player. Values are events/attempts (rate). Sampling uncertainty is not estimated.", props.Text{Size: 6.5}), row.New(3))
	return rows
}

func playerSetRows(player Player, sets []SetInfo) []core.Row {
	rows := []core.Row{text.NewAutoRow("Set tables: green = best set value; red = worst; ties share highlights. Equal, missing and volume values stay neutral. Skill counts require 80% grading; rates also require 20 attempts. Counts depend on opportunities.", props.Text{Size: 7}), row.New(3), tableRow([]int{1000}, []string{"Scoring and skills by set (Pts = aces + kills + blocks)"}, shadeHeader, 5, 8, fontstyle.Normal)}
	coreWidths := []int{70}
	for range 15 {
		coreWidths = append(coreWidths, 58)
	}
	coreWidths = append(coreWidths, 60)
	rows = append(rows,
		tableRow(coreWidths, append([]string{"Set"}, "Pts", "Srv", "Err", "Ace", "Ace%", "Rec", "Err", "Pos%", "Perf%", "Atk", "Err", "Blo", "Kill", "K%", "Eff%", "Block"), shadeHeader, 5, 6.5, fontstyle.Normal))
	var corePeers, otherPeers, rallyPeers [][]overviewMetric
	for _, set := range sets {
		period := playerPeriod(player, set.Number)
		corePeers = append(corePeers, playerOverviewMetrics(periodPlayer(period)))
		otherPeers = append(otherPeers, otherSkillMetrics(period))
		rallyPeers = append(rallyPeers, playerRallyMetrics(period.Rallies))
	}
	for i, set := range sets {
		p := playerPeriod(player, set.Number)
		values := playerValues(periodPlayer(p))
		r := tableRow(coreWidths, append([]string{strconv.Itoa(set.Number)}, values...), alternatingShade(i+1), 5, 7, fontstyle.Normal)
		colorOverviewRow(r, 1, corePeers[i], corePeers, values, 7)
		rows = append(rows, r)
	}
	rows = append(rows, row.New(2), tableRow([]int{1000}, []string{"Other skills by set: contacts, positive or perfect, errors"}, shadeHeader, 5, 8, fontstyle.Normal))
	otherWidths := []int{100, 100, 100, 100, 100, 100, 100, 100, 100, 100}
	rows = append(rows, tableRow(otherWidths, []string{"Set", "Dig", "Pos", "Err", "Set", "Pos", "Err", "Free", "Pos", "Err"}, shadeHeader, 5, 7, fontstyle.Normal))
	for i, set := range sets {
		p := playerPeriod(player, set.Number)
		values := []string{strconv.Itoa(set.Number)}
		for _, s := range []SkillStats{p.Dig, p.Set, p.Freeball} {
			values = append(values, strconv.Itoa(s.Total), strconv.Itoa(s.Positive), strconv.Itoa(s.Errors))
		}
		r := tableRow(otherWidths, values, alternatingShade(i+1), 5, 7, fontstyle.Normal)
		colorOverviewRow(r, 1, otherPeers[i], otherPeers, values[1:], 7)
		rows = append(rows, r)
	}
	rows = append(rows, row.New(2), tableRow([]int{1000}, []string{"Rallies attributed to this player's serve or reception"}, shadeHeader, 5, 8, fontstyle.Normal))
	rallyWidths := []int{100, 150, 150, 150, 150, 150, 150}
	rows = append(rows, tableRow(rallyWidths, []string{"Set", "Served", "BP won", "BP%", "Received", "Rallies won", "Won%"}, shadeHeader, 5, 7, fontstyle.Normal))
	for i, set := range sets {
		p := playerPeriod(player, set.Number)
		r := rallyTableRow(rallyWidths, strconv.Itoa(set.Number), p.Rallies, alternatingShade(i+1))
		colorOverviewRow(r, 1, rallyPeers[i], rallyPeers, playerRallyValues(p.Rallies), 7)
		rows = append(rows, r)
	}
	rows = append(rows, rallyTableRow(rallyWidths, "Total", player.Rallies, shadeHeader), row.New(2),
		tableRow([]int{1000}, []string{"Rallies by team setter position"}, shadeHeader, 5, 8, fontstyle.Normal))
	positionWidths := []int{333, 333, 334}
	for first := 1; first <= 6; first += 3 {
		values := make([]string, 3)
		for i := range values {
			position := first + i
			stats := player.Rotations[position]
			values[i] = fmt.Sprintf("%d: BP %d/%d, Rec won %d/%d", position, stats.Breakpoints, stats.ServeRallies, stats.ReceptionWins, stats.ReceptionRallies)
		}
		rows = append(rows, tableRow(positionWidths, values, alternatingShade(first), 5, 7, fontstyle.Normal))
	}
	if player.Rotations[0].ServeRallies+player.Rotations[0].ReceptionRallies > 0 {
		stats := player.Rotations[0]
		rows = append(rows, tableRow([]int{1000}, []string{fmt.Sprintf("Unknown position: BP %d/%d, Rec won %d/%d", stats.Breakpoints, stats.ServeRallies, stats.ReceptionWins, stats.ReceptionRallies)}, shadePlain, 5, 7, fontstyle.Normal))
	}
	return rows
}

func playerPeriod(player Player, set int) PlayerPeriod {
	if period := player.Sets[set]; period != nil {
		return *period
	}
	return PlayerPeriod{}
}

func rallyTableRow(widths []int, label string, stats RallyStats, shade rowShade) core.Row {
	return tableRow(widths, append([]string{label}, playerRallyValues(stats)...), shade, 5, 7, fontstyle.Normal)
}

func playerPageRows(team Team, player Player, period string, highlights [][]*props.Color) []core.Row {
	rows := []core.Row{
		tableRow([]int{1000}, []string{fmt.Sprintf("%s  |  #%d %s", team.Name, player.Number, player.Name)}, shadeHeader, 7, 10, fontstyle.Bold),
		text.NewAutoRow(period, props.Text{Size: 7, Top: 1.5, Bottom: .5}),
		row.New(2),
	}
	role := "Player"
	if player.Libero {
		role = "Libero"
	}
	rows = append(rows, tableRow([]int{250, 750}, []string{"Role", role}, shadePlain, 5, 8, fontstyle.Normal), row.New(4))

	rows = append(rows, actionRows(player, highlights)...)

	rows = append(rows, row.New(2), text.NewAutoRow("Attack Eff% = (kills - errors - blocked) / attacks. Skill rates divide by recorded contacts; - = unavailable.", props.Text{Size: 7}), row.New(3))
	rows = append(rows, playerDetailRows(player, team.Total)...)
	return rows
}

func playerRateValues(p Player, prefix string) []string {
	rates := []observedRate{
		{p.Serve.Winners, p.Serve.Total}, {p.Serve.Errors, p.Serve.Total},
		{p.Reception.Positive, p.Reception.Total}, {p.Reception.Perfect, p.Reception.Total},
		{p.Attack.Winners, p.Attack.Total}, {p.Attack.Errors, p.Attack.Total},
		{p.Block.Winners, p.Block.Total}, {p.Block.Errors, p.Block.Total},
	}
	values := make([]string, len(rates))
	for i, rate := range rates {
		values[i] = prefix + rate.String()
	}
	return values
}
