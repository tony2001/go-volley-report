package volleyreport

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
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

type piePart struct {
	label string
	count int
	color color.RGBA
}

type playerSkill struct {
	name  string
	stats SkillStats
}

func addPlayerPages(m core.Maroto, summary *Summary) error {
	locations := map[[2]int][]LocatedContact{}
	for _, contact := range summary.Locations {
		key := [2]int{contact.Team, contact.Player}
		locations[key] = append(locations[key], contact)
	}
	for teamIndex, team := range &summary.Teams {
		for _, player := range team.Players {
			rows, err := playerPageRows(team.Name, player, summary.Sets)
			if err != nil {
				return fmt.Errorf("%s #%d: %w", team.Name, player.Number, err)
			}
			rows = append(reportScopeRows(summary), rows...)
			m.AddPages(page.New().Add(rows...))
			rows, err = playerDirectionRows(team.Name, player, locations[[2]int{teamIndex, player.Number}])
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

func playerDirectionRows(teamName string, player Player, contacts []LocatedContact) ([]core.Row, error) {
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
		if contact.Start != nil && contact.End != nil {
			plotted[index]++
		}
	}
	if plotted[0]+plotted[1] == 0 {
		return nil, nil
	}
	images := make([]core.Col, len(skills))
	coverage := make([]string, len(skills))
	for i, contacts := range skills {
		data, err := courtChart(contacts)
		if err != nil {
			return nil, err
		}
		images[i] = pdfimage.NewFromBytesCol(500, data, extension.Png, props.Rect{
			Percent: 75, Center: true, JustReferenceWidth: true,
		})
		coverage[i] = fmt.Sprintf("%d/%d directions; %d missing coordinates", plotted[i], len(contacts), len(contacts)-plotted[i])
	}
	rows := make([]core.Row, 0, 7)
	rows = append(rows,
		tableRow([]int{1000}, []string{fmt.Sprintf("%s  |  #%d %s - Directions", teamName, player.Number, player.Name)}, shadeHeader, 7, 10, fontstyle.Bold),
		row.New(3),
		tableRow([]int{500, 500}, []string{"Serve", "Attack"}, shadeHeader, 6, 9, fontstyle.Bold),
		tableRow([]int{500, 500}, coverage, shadePlain, 6, 8, fontstyle.Normal),
		row.New(145).Add(images...),
	)
	return append(rows, courtDirectionLegendRows()...), nil
}

func playerDetailRows(player Player, sets []SetInfo) []core.Row {
	rows := []core.Row{
		tableRow([]int{1000}, []string{"Match rates"}, shadeHeader, 5, 8, fontstyle.Normal),
	}
	rateWidths := []int{125, 125, 125, 125, 125, 125, 125, 125}
	rows = append(rows,
		tableRow(rateWidths, []string{"Ace%", "Serve err%", "Rec pos%", "Rec perfect%", "Attack kill%", "Attack err%", "Block kill%", "Block err%"}, shadeHeader, 5, 6.8, fontstyle.Normal),
		tableRow(rateWidths, []string{
			percent(player.Serve.Winners, player.Serve.Total), percent(player.Serve.Errors, player.Serve.Total),
			percent(player.Reception.Positive, player.Reception.Total), percent(player.Reception.Perfect, player.Reception.Total),
			percent(player.Attack.Winners, player.Attack.Total), percent(player.Attack.Errors, player.Attack.Total),
			percent(player.Block.Winners, player.Block.Total), percent(player.Block.Errors, player.Block.Total),
		}, shadePlain, 6, 8, fontstyle.Normal), row.New(2),
		tableRow([]int{1000}, []string{"Dig, set, and freeball"}, shadeHeader, 5, 8, fontstyle.Normal))
	extraWidths := []int{250, 150, 150, 150, 150, 150}
	rows = append(rows, tableRow(extraWidths, []string{"Skill", "Contacts", "Positive", "Errors", "Positive%", "Error%"}, shadeHeader, 5, 7, fontstyle.Normal))
	for i, skill := range []playerSkill{{"Dig", player.Dig}, {"Set", player.Set}, {"Freeball", player.Freeball}} {
		s := skill.stats
		rows = append(rows, tableRow(extraWidths, []string{skill.name, strconv.Itoa(s.Total), strconv.Itoa(s.Positive), strconv.Itoa(s.Errors), percent(s.Positive, s.Total), percent(s.Errors, s.Total)}, alternatingShade(i+1), 5, 7, fontstyle.Normal))
	}
	rows = append(rows, row.New(2), tableRow([]int{1000}, []string{"Skills by set: contacts, wins or positive evaluations, errors"}, shadeHeader, 5, 8, fontstyle.Normal))
	coreWidths := []int{70, 78, 78, 78, 78, 78, 78, 78, 78, 78, 78, 75, 75}
	rows = append(rows, tableRow([]int{70, 234, 234, 234, 228}, []string{"Set", "Serve", "Reception", "Attack", "Block"}, shadeHeader, 5, 7, fontstyle.Normal),
		tableRow(coreWidths, []string{"", "Tot", "Ace", "Err", "Tot", "Pos", "Err", "Tot", "Kill", "Err", "Tot", "Kill", "Err"}, shadeHeader, 5, 6.8, fontstyle.Normal))
	for i, set := range sets {
		p := playerPeriod(player, set.Number)
		values := []string{strconv.Itoa(set.Number)}
		for _, group := range []struct {
			stats  SkillStats
			middle int
		}{
			{p.Serve, p.Serve.Winners},
			{p.Reception, p.Reception.Positive},
			{p.Attack, p.Attack.Winners},
			{p.Block, p.Block.Winners},
		} {
			values = append(values, strconv.Itoa(group.stats.Total), strconv.Itoa(group.middle), strconv.Itoa(group.stats.Errors))
		}
		rows = append(rows, tableRow(coreWidths, values, alternatingShade(i+1), 5, 7, fontstyle.Normal))
	}
	rows = append(rows, row.New(2), tableRow([]int{1000}, []string{"Other skills by set: contacts, positive evaluations, errors"}, shadeHeader, 5, 8, fontstyle.Normal))
	otherWidths := []int{100, 100, 100, 100, 100, 100, 100, 100, 100, 100}
	rows = append(rows, tableRow(otherWidths, []string{"Set", "Dig", "Pos", "Err", "Set", "Pos", "Err", "Free", "Pos", "Err"}, shadeHeader, 5, 7, fontstyle.Normal))
	for i, set := range sets {
		p := playerPeriod(player, set.Number)
		values := []string{strconv.Itoa(set.Number)}
		for _, s := range []SkillStats{p.Dig, p.Set, p.Freeball} {
			values = append(values, strconv.Itoa(s.Total), strconv.Itoa(s.Positive), strconv.Itoa(s.Errors))
		}
		rows = append(rows, tableRow(otherWidths, values, alternatingShade(i+1), 5, 7, fontstyle.Normal))
	}
	rows = append(rows, row.New(2), tableRow([]int{1000}, []string{"Rallies attributed to this player's serve or reception"}, shadeHeader, 5, 8, fontstyle.Normal))
	rallyWidths := []int{100, 150, 150, 150, 150, 150, 150}
	rows = append(rows, tableRow(rallyWidths, []string{"Set", "Served", "BP won", "BP%", "Received", "Rallies won", "Won%"}, shadeHeader, 5, 7, fontstyle.Normal))
	for i, set := range sets {
		p := playerPeriod(player, set.Number)
		rows = append(rows, rallyTableRow(rallyWidths, strconv.Itoa(set.Number), p.Rallies, alternatingShade(i+1)))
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
	return tableRow(widths, []string{label, strconv.Itoa(stats.ServeRallies), strconv.Itoa(stats.Breakpoints), percent(stats.Breakpoints, stats.ServeRallies), strconv.Itoa(stats.ReceptionRallies), strconv.Itoa(stats.ReceptionWins), percent(stats.ReceptionWins, stats.ReceptionRallies)}, shade, 5, 7, fontstyle.Normal)
}

func playerPageRows(teamName string, player Player, sets []SetInfo) ([]core.Row, error) {
	skills := []playerSkill{
		{"Serve", player.Serve},
		{"Reception", player.Reception},
		{"Attack", player.Attack},
		{"Block", player.Block},
	}
	rows := []core.Row{
		tableRow([]int{1000}, []string{fmt.Sprintf("%s  |  #%d %s", teamName, player.Number, player.Name)}, shadeHeader, 7, 10, fontstyle.Bold),
		row.New(3),
	}
	role := "Player"
	if player.Libero {
		role = "Libero"
	}
	rows = append(rows, tableRow([]int{250, 750}, []string{"Role", role}, shadePlain, 5, 8, fontstyle.Normal), row.New(4))

	widths := []int{160, 100, 100, 100, 100, 100, 100, 120, 120}
	rows = append(rows, tableRow(widths, []string{"Skill", "Total", "Winners", "Errors", "Blocked", "Positive", "Perfect", "Efficiency", "Eff%"}, shadeHeader, 6, 7.5, fontstyle.Normal))
	for i, skill := range skills {
		s := skill.stats
		efficiency, efficiencyPercent := skillEfficiency(skill)
		values := []string{
			skill.name, strconv.Itoa(s.Total), strconv.Itoa(s.Winners), strconv.Itoa(s.Errors),
			strconv.Itoa(s.Blocked), strconv.Itoa(s.Positive), strconv.Itoa(s.Perfect), efficiency, efficiencyPercent,
		}
		rows = append(rows, tableRow(widths, values, alternatingShade(i+1), 6, 7.5, fontstyle.Normal))
	}
	rows = append(rows, row.New(3), tableRow([]int{1000}, []string{"Skill outcomes"}, shadeHeader, 5, 8, fontstyle.Normal))
	pies := make([][]piePart, len(skills))
	for i, skill := range skills {
		pies[i] = skillPieParts(skill.name, skill.stats)
	}
	rows = append(rows, tableRow([]int{250, 250, 250, 250}, []string{"Serve", "Reception", "Attack", "Block"}, shadePlain, 4, 7, fontstyle.Bold))
	images := make([]core.Col, len(skills))
	for j := range images {
		data, err := drawPie(pies[j])
		if err != nil {
			return nil, err
		}
		images[j] = pdfimage.NewFromBytesCol(250, data, extension.Png, props.Rect{Percent: 55, Center: true, JustReferenceWidth: true})
	}
	rows = append(rows, row.New(28).Add(images...))
	rows = append(rows, pieLegendRows(pies)...)
	rows = append(rows, playerDetailRows(player, sets)...)
	return rows, nil
}

func skillEfficiency(skill playerSkill) (efficiency, rate string) {
	s := skill.stats
	switch skill.name {
	case "Attack":
		net := attackEfficiency(s)
		return strconv.Itoa(net), percent(net, s.Total)
	case "Serve", "Reception", "Block":
		return strconv.Itoa(s.Efficiency), percent(s.Efficiency, s.Total)
	default:
		return "-", "-"
	}
}

func skillPieParts(name string, s SkillStats) []piePart {
	green := color.RGBA{62, 150, 85, 255}
	red := color.RGBA{190, 75, 75, 255}
	blue := color.RGBA{80, 145, 190, 255}
	orange := color.RGBA{215, 150, 55, 255}
	grey := color.RGBA{200, 205, 208, 255}
	remaining := s.Total
	add := func(label string, n int, c color.RGBA) piePart {
		n = min(max(n, 0), remaining)
		remaining -= n
		return piePart{label, n, c}
	}
	var parts []piePart
	switch name {
	case "Reception":
		parts = append(parts, add("Perfect", s.Perfect, green), add("Pos only", s.Positive-s.Perfect, blue), add("Errors", s.Errors, red))
	case "Attack":
		parts = append(parts, add("Winners", s.Winners, green), add("Blocked", s.Blocked, orange), add("Errors", s.Errors, red))
	default:
		parts = append(parts, add("Winners", s.Winners, green), add("Errors", s.Errors, red))
	}
	return append(parts, piePart{"Other", remaining, grey})
}

func pieLegendRows(pies [][]piePart) []core.Row {
	maxParts := 0
	for _, parts := range pies {
		maxParts = max(maxParts, len(parts))
	}
	rows := make([]core.Row, maxParts)
	for i := range rows {
		columns := make([]core.Col, 0, len(pies))
		for _, parts := range pies {
			if i >= len(parts) {
				columns = append(columns, text.NewCol(250, ""))
				continue
			}
			part := parts[i]
			shade := props.Color{Red: int(part.color.R), Green: int(part.color.G), Blue: int(part.color.B)}
			if part.label == "Other" {
				shade = props.Color{Red: 105, Green: 110, Blue: 115}
			}
			columns = append(columns, text.NewCol(250, fmt.Sprintf("%s %d", part.label, part.count), props.Text{Size: 6.5, Color: &shade}))
		}
		rows[i] = row.New(3.5).Add(columns...)
	}
	return rows
}

func drawPie(parts []piePart) ([]byte, error) {
	const size, center, radius = 280, 140, 118
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	total := 0
	for _, part := range parts {
		total += part.count
	}
	for y := range size {
		for x := range size {
			dx, dy := x-center, y-center
			if dx*dx+dy*dy > radius*radius {
				img.SetRGBA(x, y, color.RGBA{255, 255, 255, 255})
				continue
			}
			if total == 0 {
				img.SetRGBA(x, y, color.RGBA{230, 230, 230, 255})
				continue
			}
			angle := math.Mod(math.Atan2(float64(dy), float64(dx))+math.Pi/2+2*math.Pi, 2*math.Pi)
			position := angle / (2 * math.Pi) * float64(total)
			for _, part := range parts {
				position -= float64(part.count)
				if position < 0 {
					img.SetRGBA(x, y, part.color)
					break
				}
			}
		}
	}
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, img); err != nil {
		return nil, fmt.Errorf("encode pie chart: %w", err)
	}
	return buffer.Bytes(), nil
}
