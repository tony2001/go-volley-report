package volleyreport

import (
	"fmt"
	"strconv"

	"github.com/johnfercher/go-tree/node"
	"github.com/johnfercher/maroto/v2/pkg/components/col"
	"github.com/johnfercher/maroto/v2/pkg/components/row"
	"github.com/johnfercher/maroto/v2/pkg/components/text"
	"github.com/johnfercher/maroto/v2/pkg/consts/align"
	"github.com/johnfercher/maroto/v2/pkg/consts/breakline"
	"github.com/johnfercher/maroto/v2/pkg/consts/fontstyle"
	"github.com/johnfercher/maroto/v2/pkg/consts/linestyle"
	"github.com/johnfercher/maroto/v2/pkg/core"
	"github.com/johnfercher/maroto/v2/pkg/core/entity"
	"github.com/johnfercher/maroto/v2/pkg/props"
)

func actionValues(label string, s SkillStats, skill int, players bool) []string {
	values := []string{}
	if players {
		values = append(values, label)
	}
	values = append(values, strconv.Itoa(s.Total))
	for _, outcome := range skillOutcomes[skill] {
		values = append(values, strconv.Itoa(gradeCount(s, outcome.grades)))
	}
	return values
}

func actionWidths(skill int, players bool) []int {
	if players {
		widths := []int{240, 70}
		weights, totalWeight := []int{}, 0
		for _, outcome := range skillOutcomes[skill] {
			weight := max(7, len(outcome.label))
			weights = append(weights, weight)
			totalWeight += weight
		}
		used := 310
		for i, weight := range weights {
			width := 690 * weight / totalWeight
			if i == len(weights)-1 {
				width = reportGridSize - used
			}
			widths = append(widths, width)
			used += width
		}
		return widths
	}
	count := 1 + len(skillOutcomes[skill])
	widths := []int{}
	for i := range count {
		width := reportGridSize / count
		if i == count-1 {
			width = reportGridSize - width*i
		}
		widths = append(widths, width)
	}
	return widths
}

func actionLabels(skill int, players bool) []string {
	labels := []string{}
	if players {
		labels = append(labels, "Player", "Contacts")
	} else {
		labels = append(labels, allSkills(Player{})[skill].name+" total")
	}
	for _, outcome := range skillOutcomes[skill] {
		labels = append(labels, outcome.label)
	}
	return labels
}

func actionRows(p Player, highlights [][]*props.Color) []core.Row {
	rows := []core.Row{}
	cards := []*skillCard{}
	for i, skill := range allSkills(p) {
		card := &skillCard{Skill: i, Stats: skill.stats}
		if highlights != nil {
			card.Colors = highlights[i]
		}
		cards = append(cards, card)
	}
	for first := 0; first < len(cards); first += 3 {
		columns := []core.Col{}
		height := 0.0
		for i := first; i < min(first+3, len(cards)); i++ {
			if i > first {
				columns = append(columns, col.New(20))
			}
			columns = append(columns, col.New(320).Add(cards[i]))
			height = max(height, cards[i].height())
		}
		rows = append(rows, row.New(height).Add(columns...), row.New(3))
	}
	return append(rows, text.NewAutoRow("Share = outcome count / skill contacts. Count colours compare named teammates: green = best; red = worst; ties share highlights. Requires 80% grading. Intermediate, equal and ungraded outcomes stay neutral.", props.Text{Size: 7, Color: &skillMuted}))
}

var (
	skillInk   = props.Color{Red: 38, Green: 52, Blue: 65}
	skillMuted = props.Color{Red: 98, Green: 111, Blue: 121}
	skillRule  = props.Color{Red: 216, Green: 223, Blue: 228}
)

// skillCard keeps decoded outcomes readable without narrow column headers.
type skillCard struct {
	Skill  int
	Stats  SkillStats
	Colors []*props.Color
}

func (*skillCard) SetConfig(_ *entity.Config) {}

func (c *skillCard) GetStructure() *node.Node[core.Structure] {
	return node.New(core.Structure{Type: "skill_outcomes", Value: allSkills(Player{})[c.Skill].name})
}

func (c *skillCard) height() float64 { return 12.5 + float64(len(skillOutcomes[c.Skill]))*3.8 }

func (c *skillCard) GetHeight(_ core.Provider, _ *entity.Cell) float64 { return c.height() }

func (c *skillCard) Render(provider core.Provider, cell *entity.Cell) {
	left, width := cell.X+2, cell.Width-4
	addText := func(value string, x, y, w, size float64, style fontstyle.Type, shade *props.Color, alignment align.Type) {
		part := entity.Cell{X: x, Y: cell.Y + y, Width: w, Height: 4}
		provider.AddText(value, &part, &props.Text{Family: "report", Size: size, Style: style, Color: shade, Align: alignment, BreakLineStrategy: breakline.EmptySpaceStrategy})
	}
	addText(allSkills(Player{})[c.Skill].name, left, 1, width-18, 9.5, fontstyle.Bold, &skillInk, align.Left)
	addText(strconv.Itoa(c.Stats.Total), left+width-18, 0, 18, 11, fontstyle.Bold, &skillInk, align.Right)
	addText("contacts", left+width-18, 4.2, 18, 6.5, fontstyle.Normal, &skillMuted, align.Right)
	rule := entity.Cell{X: left, Y: cell.Y + 7.5, Width: width}
	provider.AddLine(&rule, &props.Line{Color: &skillRule, Thickness: 0.15, Style: linestyle.Solid, SizePercent: 100})
	addText("Outcome", left, 8.3, width-18, 6.5, fontstyle.Normal, &skillMuted, align.Left)
	addText("Count", left+width-18, 8.3, 8, 6.5, fontstyle.Normal, &skillMuted, align.Right)
	addText("Share", left+width-10, 8.3, 10, 6.5, fontstyle.Normal, &skillMuted, align.Right)
	values := actionValues("", c.Stats, c.Skill, false)
	for i, outcome := range skillOutcomes[c.Skill] {
		y := 11.5 + float64(i)*3.8
		value := values[i+1]
		if c.Colors != nil {
			background := entity.Cell{X: left + width - 18, Y: cell.Y + y + 1.9, Width: 8}
			provider.AddLine(&background, &props.Line{Color: c.Colors[i+2], Thickness: 3.8, Style: linestyle.Solid, SizePercent: 100})
		}
		count, _ := strconv.Atoi(value)
		shade, weight := &skillInk, fontstyle.Bold
		if count == 0 {
			shade, weight = &skillMuted, fontstyle.Normal
		}
		if c.Colors != nil && c.Colors[i+2] != &neutralCell {
			shade, weight = &skillInk, fontstyle.Bold
		}
		addText(outcome.label, left, y, width-19, 8.3, fontstyle.Normal, shade, align.Left)
		addText(value, left+width-18, y, 8, 9, weight, shade, align.Right)
		addText(percent(count, c.Stats.Total), left+width-10, y, 10, 7.5, fontstyle.Normal, &skillMuted, align.Right)
	}
}

func teamActionRows(team Team) []core.Row {
	rows := []core.Row{tableRow([]int{1000}, []string{team.Name + " | All actions by player"}, shadeHeader, 7, 10, fontstyle.Bold), row.New(2)}
	rows = append(rows, legendRows()...)
	rows = append(rows, row.New(2))
	rows = append(rows, text.NewAutoRow("Outcome highlights compare named players: green = best count; red = worst; ties share highlights. Contacts, intermediate outcomes, ungraded and equal columns stay neutral. Requires 80% grading. Counts depend on opportunities.", props.Text{Size: 7}), row.New(2))
	period := TeamPeriod{}
	for _, stats := range team.Sets {
		if stats != nil {
			addPeriod(&period, *stats)
		}
	}
	rows = append(rows, row.New(2),
		tableRow([]int{250, 150, 150, 150, 150, 150}, []string{"Rally metric", "Won", "Rallies", "Win%", "Lost", "Loss%"}, shadeHeader, 5, 7, fontstyle.Bold))
	for i, metric := range []struct {
		label      string
		won, total int
	}{
		{"Breakpoint (serving)", period.Breakpoints, period.ServeRallies},
		{"Sideout (receiving)", period.Sideouts, period.ReceiveRallies},
		{"After recorded reception", period.ReceptionWins, period.ReceptionRallies},
	} {
		lost := metric.total - metric.won
		values := []string{metric.label, strconv.Itoa(metric.won), strconv.Itoa(metric.total), percent(metric.won, metric.total), strconv.Itoa(lost), percent(lost, metric.total)}
		rows = append(rows, tableRow([]int{250, 150, 150, 150, 150, 150}, values, alternatingShade(i+1), 5, 7, fontstyle.Normal))
	}
	rows = append(rows, row.New(2), text.NewAutoRow("Rally rates use completed, single-point rallies with the required serve/reception recorded. Score jumps are excluded.", props.Text{Size: 7}), row.New(2))
	for skillIndex, skill := range allSkills(team.Total) {
		if skill.stats.Total == 0 {
			rows = append(rows, row.New(4), text.NewAutoRow(skill.name+" — 0 recorded contacts", props.Text{Size: 8, Color: &skillMuted}))
			continue
		}
		table := &teamSkillTable{Skill: skillIndex, Total: skill.stats}
		assigned := SkillStats{}
		for _, player := range team.Players {
			stats := allSkills(player)[skillIndex].stats
			addSkill(&assigned, stats)
			if stats.Total == 0 {
				continue
			}
			label := fmt.Sprintf("#%d %s", player.Number, player.Name)
			table.Players = append(table.Players, skillTablePlayer{Name: label, Stats: stats})
		}
		unassigned := skill.stats
		unassigned.Total -= assigned.Total
		for i, n := range assigned.Evaluations {
			unassigned.Evaluations[i] -= n
		}
		if unassigned.Total > 0 {
			table.Players = append(table.Players, skillTablePlayer{Name: "Unknown player", Stats: unassigned, Unassigned: true})
		}
		rows = append(rows, row.New(4), row.New().Add(col.New(reportGridSize).Add(table)))
	}
	return rows
}

type skillTablePlayer struct {
	Name       string
	Stats      SkillStats
	Unassigned bool
}

func (t *teamSkillTable) highlights() [][]*props.Color {
	directions := make([]int, 2+len(skillOutcomes[t.Skill]))
	for i, outcome := range skillOutcomes[t.Skill] {
		directions[i+2] = outcome.direction(t.Skill)
	}
	peers := make([][]overviewMetric, len(t.Players))
	for i, player := range t.Players {
		stats := player.Stats
		if player.Unassigned {
			stats = SkillStats{}
		}
		peers[i] = skillOverviewMetrics(stats, actionValues(player.Name, player.Stats, t.Skill, true), directions)
	}
	colors := make([][]*props.Color, len(peers))
	for i, metrics := range peers {
		colors[i] = metricHighlights(metrics, peers)
	}
	return colors
}

// teamSkillTable stays on one page so its title and labels cannot be orphaned.
type teamSkillTable struct {
	Skill   int
	Total   SkillStats
	Players []skillTablePlayer
}

func (*teamSkillTable) SetConfig(_ *entity.Config) {}

func (t *teamSkillTable) GetStructure() *node.Node[core.Structure] {
	return node.New(core.Structure{Type: "team_skill_table", Value: allSkills(Player{})[t.Skill].name})
}

func (t *teamSkillTable) rowHeight(provider core.Provider, cell *entity.Cell, values []string) float64 {
	height := 4.5
	for i, width := range actionWidths(t.Skill, true) {
		prop := &props.Text{Family: "report", Size: 7.5, Style: fontstyle.Bold, Left: 1.5, Right: 1.5, BreakLineStrategy: breakline.EmptySpaceStrategy}
		lines := provider.GetLinesQuantity(values[i], prop, cell.Width*float64(width)/reportGridSize-3)
		height = max(height, 2+float64(lines)*provider.GetFontHeight(&props.Font{Family: "report", Size: 7.5}))
	}
	return height
}

func (t *teamSkillTable) GetHeight(provider core.Provider, cell *entity.Cell) float64 {
	height := 7 + t.rowHeight(provider, cell, actionLabels(t.Skill, true))
	for _, player := range t.Players {
		height += t.rowHeight(provider, cell, actionValues(player.Name, player.Stats, t.Skill, true))
	}
	return height + t.rowHeight(provider, cell, actionValues("Team total", t.Total, t.Skill, true)) + 1
}

func (t *teamSkillTable) Render(provider core.Provider, cell *entity.Cell) {
	title := entity.Cell{X: cell.X, Y: cell.Y, Width: cell.Width, Height: 6}
	provider.AddText(allSkills(Player{})[t.Skill].name, &title, &props.Text{Family: "report", Size: 10, Style: fontstyle.Bold, Color: &skillInk, Align: align.Left})
	provider.AddText(fmt.Sprintf("%d contacts", t.Total.Total), &title, &props.Text{Family: "report", Size: 8, Color: &skillMuted, Align: align.Right})
	y := cell.Y + 7
	rule := func(position float64) {
		line := entity.Cell{X: cell.X, Y: position, Width: cell.Width}
		provider.AddLine(&line, &props.Line{Color: &skillRule, Thickness: 0.15, Style: linestyle.Solid, SizePercent: 100})
	}
	drawRow := func(values []string, heading, total, alternate bool, colors []*props.Color) {
		height := t.rowHeight(provider, cell, values)
		if alternate {
			background := entity.Cell{X: cell.X, Y: y + height/2, Width: cell.Width}
			provider.AddLine(&background, &props.Line{Color: &props.Color{Red: 245, Green: 247, Blue: 248}, Thickness: height, Style: linestyle.Solid, SizePercent: 100})
		}
		x := cell.X
		for i, gridWidth := range actionWidths(t.Skill, true) {
			width := cell.Width * float64(gridWidth) / reportGridSize
			if i > 0 && colors != nil {
				background := entity.Cell{X: x, Y: y + height/2, Width: width}
				provider.AddLine(&background, &props.Line{Color: colors[i], Thickness: height, Style: linestyle.Solid, SizePercent: 100})
			}
			part := entity.Cell{X: x, Y: y + 1, Width: width, Height: height - 1}
			alignment, shade, weight := align.Right, &skillInk, fontstyle.Normal
			if i == 0 {
				alignment = align.Left
			}
			if heading || total {
				weight = fontstyle.Bold
			}
			if heading || values[i] == "0" {
				shade = &skillMuted
			}
			if colors != nil && colors[i] != &neutralCell {
				shade, weight = &skillInk, fontstyle.Bold
			}
			provider.AddText(values[i], &part, &props.Text{Family: "report", Size: 7.5, Style: weight, Color: shade, Align: alignment, Left: 1.5, Right: 1.5, BreakLineStrategy: breakline.EmptySpaceStrategy})
			x += width
		}
		y += height
	}
	drawRow(actionLabels(t.Skill, true), true, false, false, nil)
	rule(y)
	colors := t.highlights()
	for i, player := range t.Players {
		drawRow(actionValues(player.Name, player.Stats, t.Skill, true), false, false, i%2 == 0, colors[i])
	}
	rule(y)
	drawRow(actionValues("Team total", t.Total, t.Skill, true), false, true, false, nil)
}

// Calculate each skill's extrema once for the team, then reuse them on every
// player profile. The appendix uses the same teamSkillTable highlight rules.
func teamActionHighlights(team Team) map[int][][]*props.Color {
	result := make(map[int][][]*props.Color, len(team.Players))
	for _, player := range team.Players {
		result[player.Number] = make([][]*props.Color, len(skillOutcomes))
	}
	for skill := range skillOutcomes {
		table := &teamSkillTable{Skill: skill}
		for _, player := range team.Players {
			table.Players = append(table.Players, skillTablePlayer{Stats: allSkills(player)[skill].stats})
		}
		colors := table.highlights()
		for i, player := range team.Players {
			result[player.Number][skill] = colors[i]
		}
	}
	return result
}
