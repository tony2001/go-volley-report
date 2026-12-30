package volleyreport

import (
	_ "embed"
	"errors"
	"fmt"
	"io"
	"strconv"

	"github.com/johnfercher/maroto/v2"
	"github.com/johnfercher/maroto/v2/pkg/components/col"
	pdfimage "github.com/johnfercher/maroto/v2/pkg/components/image"
	"github.com/johnfercher/maroto/v2/pkg/components/line"
	pdfpage "github.com/johnfercher/maroto/v2/pkg/components/page"
	"github.com/johnfercher/maroto/v2/pkg/components/row"
	"github.com/johnfercher/maroto/v2/pkg/components/text"
	"github.com/johnfercher/maroto/v2/pkg/config"
	"github.com/johnfercher/maroto/v2/pkg/consts/align"
	"github.com/johnfercher/maroto/v2/pkg/consts/border"
	"github.com/johnfercher/maroto/v2/pkg/consts/extension"
	"github.com/johnfercher/maroto/v2/pkg/consts/fontstyle"
	"github.com/johnfercher/maroto/v2/pkg/core"
	"github.com/johnfercher/maroto/v2/pkg/fontrepository"
	"github.com/johnfercher/maroto/v2/pkg/props"
)

const reportGridSize = 1000

const (
	shadePlain rowShade = iota
	shadeAlternate
	shadeHeader
)

//go:embed fonts/RobotoCondensed-Regular.ttf
var reportFont []byte

//go:embed fonts/RobotoCondensed-Bold.ttf
var reportBoldFont []byte

var (
	headerColor = props.Color{Red: 145, Green: 165, Blue: 176}
	stripeColor = props.Color{Red: 237, Green: 237, Blue: 237}
)

type rowShade int

// writeDefaultPDF renders the indoor ov1 report structure with grouped statistics,
// set summaries, a score-difference plot, and rotation and attack-phase panels.
func writeDefaultPDF(w io.Writer, summary *Summary) error {
	return writeReportPDF(w, summary, false)
}

func writeExtendedPDF(w io.Writer, summary *Summary) error {
	return writeReportPDF(w, summary, true)
}

func writeReportPDF(w io.Writer, summary *Summary, chartsOnSeparatePage bool) error {
	if summary == nil {
		return errors.New("nil summary")
	}
	fonts, err := fontrepository.New().
		AddUTF8FontFromBytes("report", fontstyle.Normal, reportFont).
		AddUTF8FontFromBytes("report", fontstyle.Bold, reportBoldFont).Load()
	if err != nil {
		return fmt.Errorf("load report font: %w", err)
	}
	cfg := config.NewBuilder().WithMaxGridSize(reportGridSize).
		WithLeftMargin(10).WithRightMargin(10).WithTopMargin(3).WithBottomMargin(5).
		WithCustomFonts(fonts).WithDefaultFont(&props.Font{Family: "report", Size: 7}).Build()
	m := maroto.New(cfg)

	reportHeader(m, summary)
	m.AddRows(reportScopeRows(summary)...)
	m.AddRows(text.NewAutoRow("Within each team table: red = worst column value, green = best; ties highlighted. Grey = intermediate, equal, volume, missing or totals.", props.Text{Size: 5.5}), row.New(1))
	m.AddRows(text.NewAutoRow("Compare players with players and sets with sets. Skill columns require 80% grading; rates also require 20 attempts. Counts depend on opportunities; these are review flags, not ability rankings.", props.Text{Size: 5.5}), row.New(2))
	for i, team := range &summary.Teams {
		if chartsOnSeparatePage && i > 0 {
			m.AddRows(row.New(4))
		}
		playerTable(m, team, summary.Sets, i)
		if chartsOnSeparatePage {
			m.AddRows(row.New(3))
		}
		setTable(m, team, summary.Sets)
		if !chartsOnSeparatePage && i == 0 && len(summary.Scores) > 0 {
			chart, err := scoreChart(summary)
			if err != nil {
				return fmt.Errorf("render score chart: %w", err)
			}
			m.AddRows(row.New(2), text.NewAutoRow(fmt.Sprintf("Score lead: home minus away | n=%d point records | each step is one recorded point; each set restarts at zero", len(summary.Scores)), props.Text{Size: 6}))
			m.AddRows(pdfimage.NewFromBytesRow(51, chart, extension.Png))
			m.AddRows(row.New(2))
		}
	}
	if chartsOnSeparatePage {
		m.AddRows(row.New(4))
	}
	footerTables(m, summary)
	addComparisonPage(m, summary)
	if chartsOnSeparatePage {
		if err := addSetChartPage(m, summary); err != nil {
			return fmt.Errorf("render set charts: %w", err)
		}
		if err := addPlayerPages(m, summary); err != nil {
			return fmt.Errorf("render player pages: %w", err)
		}
	}
	for _, team := range summary.Teams {
		rows := append(reportScopeRows(summary), teamActionRows(team)...)
		m.AddPages(pdfpage.New().Add(rows...))
	}
	doc, err := m.Generate()
	if err != nil {
		return fmt.Errorf("generate PDF: %w", err)
	}
	data := doc.GetBytes()
	n, err := w.Write(data)
	if err != nil {
		return fmt.Errorf("write PDF: %w", err)
	}
	if n != len(data) {
		return io.ErrShortWrite
	}
	return nil
}

func addSetChartPage(m core.Maroto, summary *Summary) error {
	chartHeight := 51.0
	if len(summary.Sets) >= 5 {
		chartHeight = 46
	}
	maximum := scoreChartMaximum(summary)
	widthRatios := setChartWidthRatios(summary)
	rows := []core.Row{
		text.NewAutoRow("Score lead by set", props.Text{Size: 14, Style: fontstyle.Bold}),
		text.NewAutoRow(reportPeriod(summary), props.Text{Size: 8, Bottom: .75}),
		text.NewAutoRow(fmt.Sprintf("Shared lead scale: -%d to +%d points. Lead = home minus away; each step is one point record, not elapsed time.", maximum, maximum), props.Text{Size: 7, Bottom: .75}),
		text.NewAutoRow("BP = wins / served rallies; SO = wins / receiving rallies. Counts describe recorded events; no performance thresholds are applied.", props.Text{Size: 7, Bottom: 2}),
	}
	for _, set := range summary.Sets {
		setSummary := *summary
		setSummary.Sets = []SetInfo{set}
		setSummary.Scores = scoresForSet(summary.Scores, set.Number)
		if len(setSummary.Scores) == 0 {
			continue
		}
		setSummary.ChartEvents = chartEventsForSet(summary.ChartEvents, set.Number)
		setSummary.Timeouts = timeoutsForSet(summary.Timeouts, set.Number)

		widthRatio := widthRatios[set.Number]
		chart, err := scoreChartWithScale(&setSummary, widthRatio, maximum)
		if err != nil {
			return fmt.Errorf("set %d: %w", set.Number, err)
		}
		rows = append(rows,
			row.New(2),
			pdfimage.NewFromBytesRow(chartHeight, chart, extension.Png),
			row.New(2),
		)
	}
	if len(rows) == 0 {
		rows = append(rows, text.NewAutoRow("No score progression is available for set charts."))
	}
	m.AddPages(pdfpage.New().Add(rows...))
	return nil
}

func setChartWidthRatios(summary *Summary) map[int]float64 {
	pointCounts := make(map[int]int, len(summary.Sets))
	for _, score := range summary.Scores {
		pointCounts[score.Set]++
	}
	fullSetPointCount := 0
	for _, set := range summary.Sets {
		if set.Number != 5 {
			fullSetPointCount = max(fullSetPointCount, pointCounts[set.Number])
		}
	}
	if fullSetPointCount == 0 {
		for _, set := range summary.Sets {
			fullSetPointCount = max(fullSetPointCount, pointCounts[set.Number])
		}
	}

	ratios := make(map[int]float64, len(summary.Sets))
	for _, set := range summary.Sets {
		// Sets 1–4 are full sets and should use the same page width even
		// when the number of rallies differs. Only the deciding set can be
		// shorter than a full set.
		ratios[set.Number] = 1
		if set.Number == 5 && fullSetPointCount > 0 {
			ratios[set.Number] = min(1, float64(pointCounts[set.Number])/float64(fullSetPointCount))
		}
	}
	return ratios
}

func scoresForSet(scores []Score, setNumber int) []Score {
	filtered := make([]Score, 0)
	for _, score := range scores {
		if score.Set == setNumber {
			filtered = append(filtered, score)
		}
	}
	return filtered
}

func chartEventsForSet(events []ChartEvent, setNumber int) []ChartEvent {
	filtered := make([]ChartEvent, 0)
	for _, event := range events {
		if event.Set == setNumber {
			filtered = append(filtered, event)
		}
	}
	return filtered
}

func timeoutsForSet(timeouts []Timeout, setNumber int) []Timeout {
	filtered := make([]Timeout, 0)
	for _, timeout := range timeouts {
		if timeout.Set == setNumber {
			filtered = append(filtered, timeout)
		}
	}
	return filtered
}

func reportCell(width int, value string, shade rowShade, left bool, size float64, style fontstyle.Type) core.Col {
	alignment := align.Center
	if left {
		alignment = align.Left
	}
	c := text.NewCol(width, value, props.Text{Size: size, Style: style, Top: 0.25, Bottom: 1, Left: 0.3, Right: 0.3, Align: alignment})
	cellStyle := &props.Cell{BorderType: border.Right, BorderColor: &props.Color{Red: 200, Green: 200, Blue: 200}, BorderThickness: 0.1}
	if shade == shadeAlternate {
		cellStyle.BackgroundColor = &stripeColor
	}
	if shade == shadeHeader {
		cellStyle.BackgroundColor = &headerColor
	}
	c.WithStyle(cellStyle)
	return c
}

func tableRow(widths []int, values []string, shade rowShade, height, size float64, style fontstyle.Type) core.Row {
	columns := make([]core.Col, len(values))
	for i, value := range values {
		columns[i] = reportCell(widths[i], value, shade, i == 0 || (i == 1 && widths[0] == 25), size, style)
	}
	return row.New(height).Add(columns...)
}

func alternatingShade(rowIndex int) rowShade {
	if rowIndex%2 != 0 {
		return shadeAlternate
	}
	return shadePlain
}

func reportHeader(m core.Maroto, s *Summary) {
	// Four aligned blocks follow the reference header: result, date, officials, sets.
	result := col.New(240).Add(
		line.New(props.Line{Color: &headerColor, Thickness: 4.5, OffsetPercent: 15, SizePercent: 100}),
		line.New(props.Line{Color: &stripeColor, Thickness: 4.5, OffsetPercent: 45, SizePercent: 100}),
		text.New("Match Result", props.Text{Size: 9, Top: 0.5, Left: 1}),
		text.New(s.Teams[0].Name, props.Text{Size: 8, Top: 5, Left: 1, Right: 5}),
		text.New(s.Teams[1].Name, props.Text{Size: 8, Top: 9.5, Left: 1, Right: 5}),
		text.New(s.Teams[0].SetsWon, props.Text{Size: 8, Top: 5, Align: align.Right, Right: 1}),
		text.New(s.Teams[1].SetsWon, props.Text{Size: 8, Top: 9.5, Align: align.Right, Right: 1})).WithStyle(&props.Cell{BorderType: border.Full, BorderThickness: 0.2})
	result.Add(&tableBorder{})
	date := col.New(170)
	officials := col.New(215)
	for _, c := range []core.Col{date, officials} {
		for _, offset := range []float64{1.75, 8.75} {
			c.Add(line.New(props.Line{
				Color: &stripeColor, Thickness: 3.5,
				OffsetPercent: offset / 15 * 100, SizePercent: 100,
			}))
		}
	}
	for i, value := range []string{"Date: " + s.Metadata.Date, "Time: " + s.Metadata.Time, "Season: " + s.Metadata.Season, "League: " + s.Metadata.League} {
		date.Add(text.New(value, props.Text{Size: 6, Top: float64(i) * 3.5, Left: 1}))
	}
	for i, value := range []string{"Referees: " + s.Referees, "City: " + s.City, "Arena: " + s.Arena, "Scout: " + s.Scout} {
		officials.Add(text.New(value, props.Text{Size: 6, Top: float64(i) * 3.5, Left: 1}))
	}
	cols := []core.Col{result, col.New(8), date, col.New(8), officials, col.New(8)}
	const setsWidth = 351
	count := len(s.Sets)
	if count == 0 {
		cols = append(cols, reportCell(setsWidth, "Scores unavailable", shadePlain, false, 7, fontstyle.Normal))
	}
	for i, set := range s.Sets {
		width := setsWidth / count
		if i == count-1 {
			width = setsWidth - width*i
		}
		duration := "Duration unavailable"
		if set.Duration != "" {
			duration = set.Duration + " min"
			if set.DurationEstimated {
				duration = "~" + duration
			}
		}
		c := col.New(width).Add(
			line.New(props.Line{Color: &headerColor, Thickness: 4.5, OffsetPercent: 15, SizePercent: 100}),
			line.New(props.Line{Color: &stripeColor, Thickness: 4.5, OffsetPercent: 45, SizePercent: 100}),
			text.New(fmt.Sprintf("Set %d", set.Number), props.Text{Top: 0.5, Align: align.Center, Size: 8}),
			text.New(set.Score, props.Text{Top: 5, Align: align.Center, Size: 8}),
			text.New(duration, props.Text{Top: 9.5, Align: align.Center, Size: 6}),
		).WithStyle(&props.Cell{BorderType: border.Full, BorderThickness: 0.2})
		c.Add(&tableBorder{})
		cols = append(cols, c)
	}
	m.AddRows(row.New(15).Add(cols...), row.New(1.5))
	for _, set := range s.Sets {
		if set.DurationEstimated {
			m.AddRows(text.NewAutoRow("~ duration: elapsed time between first and last timestamped rally events; partial files may cover only part of a set.", props.Text{Size: 6, Bottom: 1.5}))
			break
		}
	}
}

func playerTable(m core.Maroto, team Team, sets []SetInfo, teamIndex int) {
	n := min(len(sets), 6)
	// Keep identical skill-column positions across teams; lineup space scales with sets.
	widths := make([]int, 0, 18+n)
	widths = append(widths, 25, 215-22*n)
	for range n {
		widths = append(widths, 22)
	}
	widths = append(widths, 45)
	for range 4 {
		widths = append(widths, 46)
	}
	for range 4 {
		widths = append(widths, 46)
	}
	for range 6 {
		widths = append(widths, 49)
	}
	widths = append(widths, 53)
	groups := []int{240 - 22*n}
	labels := []string{team.Name}
	if n > 0 {
		groups = append(groups, 22*n)
		labels = append(labels, "Set")
	}
	groups = append(groups, 45, 184, 184, 294, 53)
	labels = append(labels, "Points", "Serve", "Reception", "Attack", "Blo")
	m.AddRows(tableRow(groups, labels, shadeHeader, 4, 7.5, fontstyle.Normal))
	headers := make([]string, 2, 18+n)
	for _, set := range sets[:n] {
		label := strconv.Itoa(set.Number)
		if set.FirstServe == teamIndex {
			label += "*"
		}
		headers = append(headers, label)
	}
	headers = append(headers, "Won", "Tot", "Err", "Ace", "Ace%", "Tot", "Err", "Pos%", "Perf%", "Tot", "Err", "Blo", "Kill", "K%", "Eff%", "Pts")
	m.AddRows(tableRow(widths, headers, shadeHeader, 3.6, 6.6, fontstyle.Normal))
	peers := make([][]overviewMetric, 0, len(team.Players))
	for _, p := range team.Players {
		peers = append(peers, playerOverviewMetrics(p))
	}
	index := 0
	for _, p := range team.Players {
		played := p.Serve.Total+p.Reception.Total+p.Attack.Total+p.Block.Total+p.Dig.Total+p.Set.Total+p.Freeball.Total > 0
		for _, v := range p.Starting {
			played = played || v != ""
		}
		if !played {
			continue
		}
		vals := make([]string, 0, 18+n)
		vals = append(vals, strconv.Itoa(p.Number), p.Name)
		for range n {
			vals = append(vals, "")
		}
		vals = append(vals, playerValues(p)...)
		r := tableRow(widths, vals, alternatingShade(index+1), 0, 6.7, fontstyle.Normal)
		colorOverviewRow(r, 2+n, playerOverviewMetrics(p), peers, playerValues(p), 6.7)
		for j, set := range sets[:n] {
			if badge := playerBadge(p, set.Number); badge != nil {
				r.GetColumns()[j+2].Add(badge)
			}
		}
		m.AddRows(r)
		index++
	}
	total := append([]string{"", "Team total"}, make([]string, n)...)
	totalRow := tableRow(widths, append(total, playerValues(team.Total)...), shadeHeader, 4, 6.7, fontstyle.Bold)
	colorOverviewRow(totalRow, 2+n, playerOverviewMetrics(team.Total), nil, playerValues(team.Total), 6.7)
	m.AddRows(totalRow)
	m.AddRows(row.New(1))
}

func count(n int) string {
	if n == 0 {
		return ""
	}
	return strconv.Itoa(n)
}

func attackEfficiency(s SkillStats) int {
	return s.Winners - s.Errors - s.Blocked
}

func playerValues(p Player) []string {
	s, r, a := p.Serve, p.Reception, p.Attack
	return []string{count(s.Winners + a.Winners + p.Block.Winners), count(s.Total), count(s.Errors), count(s.Winners), percent(s.Winners, s.Total), count(r.Total), count(r.Errors), percent(r.Positive, r.Total), percent(r.Perfect, r.Total), count(a.Total), count(a.Errors), count(a.Blocked), count(a.Winners), percent(a.Winners, a.Total), percent(attackEfficiency(a), a.Total), count(p.Block.Winners)}
}

func setTable(m core.Maroto, team Team, sets []SetInfo) {
	// Staff occupies the left 18%; set summaries occupy the remaining width.
	widths := make([]int, 0, 25)
	widths = append(widths, 180, 45)
	for range 5 {
		widths = append(widths, 30)
	}
	for range 5 {
		widths = append(widths, 31)
	}
	for range 6 {
		widths = append(widths, 33)
	}
	for range 6 {
		widths = append(widths, 40)
	}
	widths = append(widths, 32)
	groups := []int{180, 45, 150, 155, 198, 240, 32}
	m.AddRows(tableRow(groups, []string{"Staff", "Set", "Points", "Serve", "Reception", "Attack", "Blo"}, shadeHeader, 3.8, 7, fontstyle.Normal))
	headers := []string{"", "", "Pts", "Ace", "Kill", "Block", "Other", "Tot", "Err", "Ace", "Ace%", "BP%", "Tot", "Err", "Pos%", "Perf%", "RecW%", "SO%", "Tot", "Err", "Blo", "Kill", "K%", "Eff%", "Pts"}
	m.AddRows(tableRow(widths, headers, shadeHeader, 3.3, 5.8, fontstyle.Normal))
	total := TeamPeriod{}
	for _, set := range sets {
		if p := team.Sets[set.Number]; p != nil {
			addPeriod(&total, *p)
		}
	}
	var peers [][]overviewMetric
	for _, set := range sets {
		if p := team.Sets[set.Number]; p != nil {
			peers = append(peers, setOverviewMetrics(*p))
		}
	}
	for i, set := range sets {
		p := team.Sets[set.Number]
		if p == nil {
			p = &TeamPeriod{}
		}
		staff := ""
		if i == 0 {
			staff = "Coach: " + team.Coach
		}
		if i == 1 && team.Assistant != "" {
			staff = "Assistant: " + team.Assistant
		}
		vals := append([]string{staff, fmt.Sprintf("Set %d", set.Number)}, periodValues(*p)...)
		r := tableRow(widths, vals, alternatingShade(i+1), 0, 5.9, fontstyle.Normal)
		colorOverviewRow(r, 2, setOverviewMetrics(*p), peers, periodValues(*p), 5.9)
		m.AddRows(r)
	}
	totalRow := tableRow(widths, append([]string{"", "Total"}, periodValues(total)...), alternatingShade(len(sets)+1), 3.8, 6, fontstyle.Bold)
	colorOverviewRow(totalRow, 2, setOverviewMetrics(total), nil, periodValues(total), 6)
	m.AddRows(totalRow)
	m.AddRows(row.New(1.5))
}

func periodValues(p TeamPeriod) []string {
	s, r, a := p.Serve, p.Reception, p.Attack
	won := s.Winners + a.Winners + p.Block.Winners
	otherPoints := "-"
	if p.PointsFor >= won {
		otherPoints = count(p.PointsFor - won)
	}
	return []string{count(p.PointsFor), count(s.Winners), count(a.Winners), count(p.Block.Winners), otherPoints, count(s.Total), count(s.Errors), count(s.Winners), percent(s.Winners, s.Total), percent(p.Breakpoints, p.ServeRallies), count(r.Total), count(r.Errors), percent(r.Positive, r.Total), percent(r.Perfect, r.Total), percent(p.ReceptionWins, p.ReceptionRallies), percent(p.Sideouts, p.ReceiveRallies), count(a.Total), count(a.Errors), count(a.Blocked), count(a.Winners), percent(a.Winners, a.Total), percent(attackEfficiency(a), a.Total), count(p.Block.Winners)}
}

func footerTables(m core.Maroto, s *Summary) {
	// Paired rotation panels surround the attack-phase comparison.
	addSeparatedRow := func(r core.Row, gaps ...int) {
		for _, index := range gaps {
			r.GetColumns()[index].WithStyle(&props.Cell{})
		}
		m.AddRows(r)
	}
	addSeparatedRow(tableRow([]int{250, 8, 484, 8, 250},
		[]string{s.Teams[0].Name, "", "Attack phase comparison", "", s.Teams[1].Name}, shadeHeader, 4, 6.5, fontstyle.Normal), 1, 3)
	rotationOrder := []int{1, 6, 5, 4, 3, 2}
	teamRotationOrders := [2][]int{
		populatedRotations(s.Teams[0], rotationOrder),
		populatedRotations(s.Teams[1], rotationOrder),
	}
	rotationWidths := [2][]int{
		rotationColumnWidths(teamRotationOrders[0]),
		rotationColumnWidths(teamRotationOrders[1]),
	}
	phaseWidths := []int{62, 62, 62, 56, 56, 62, 62, 62}
	allWidths := append([]int{}, rotationWidths[0]...)
	allWidths = append(allWidths, 8)
	allWidths = append(allWidths, phaseWidths...)
	allWidths = append(allWidths, 8)
	allWidths = append(allWidths, rotationWidths[1]...)
	header := make([]string, 1, 12+len(teamRotationOrders[0])+len(teamRotationOrders[1]))
	for _, position := range teamRotationOrders[0] {
		header = append(header, fmt.Sprintf("P%d", position))
	}
	header = append(header, "", "Err", "Blo", "K%", "Tot", "Tot", "K%", "Blo", "Err", "", "")
	for _, position := range teamRotationOrders[1] {
		header = append(header, fmt.Sprintf("P%d", position))
	}
	addSeparatedRow(tableRow(allWidths, header, shadeHeader, 3.4, 5.8, fontstyle.Normal), len(rotationWidths[0]), len(rotationWidths[0])+1+len(phaseWidths))
	metrics := []string{"Pts diff", "Srv ral", "BP%", "Ace%", "Rec ral", "SO%", "Perf%"}
	for j, metric := range metrics {
		values := []string{}
		for team := range 2 {
			values = append(values, metric)
			for _, rotation := range teamRotationOrders[team] {
				values = append(values, rotationValue(s.Teams[team].Rotations[rotation], j))
			}
			if team == 0 {
				values = append(values, "")
				switch {
				case j%2 == 0 && j < 6:
					names := []string{"1st attack after pos. reception (R+#)", "1st attack after neg. reception (R-!)", "Attack in transition"}
					// Phase titles span the central panel on alternating rows.
					values = append(values, names[j/2], "", "", "", "", "", "", "")
				case j < 6:
					a, b := s.Teams[0].Phases[j/2], s.Teams[1].Phases[j/2]
					values = append(values, attackPhaseValues(a, b)...)
				default:
					values = append(values, "", "", "", "", "", "", "", "")
				}
				values = append(values, "")
			}
		}
		if j%2 == 0 && j < 6 {
			ws := append([]int{}, rotationWidths[0]...)
			ws = append(ws, 8, 484, 8)
			ws = append(ws, rotationWidths[1]...)
			leftEnd := len(rotationWidths[0])
			centerEnd := leftEnd + 2 + len(phaseWidths)
			vs := append([]string{}, values[:leftEnd]...)
			vs = append(vs, "", values[leftEnd+1], "")
			vs = append(vs, values[centerEnd:]...)
			addSeparatedRow(tableRow(ws, vs, alternatingShade(j+1), 3.7, 5.8, fontstyle.Normal), leftEnd, leftEnd+2)
		} else {
			addSeparatedRow(tableRow(allWidths, values, alternatingShade(j+1), 3.7, 5.8, fontstyle.Normal), len(rotationWidths[0]), len(rotationWidths[0])+1+len(phaseWidths))
		}
	}
	m.AddRows(text.NewAutoRow("Lineup badges show starting positions and substitution targets; a dot means the replaced player is unknown. Rally rates omit score corrections and rallies without a recorded serve.", props.Text{Size: 5.3, Top: 2.5, Bottom: .75, VerticalPadding: .5}))
	m.AddRows(text.NewAutoRow("Attack phases are inferred from contact order. Phase counts include zeros; - = no attempts for a rate. Left = home team; right = away team. Exact parity with datavolley's classification has not been established.", props.Text{Size: 5.3, Top: .5, Bottom: .5, VerticalPadding: .5}))
}

func populatedRotations(team Team, order []int) []int {
	rotations := make([]int, 0, len(order))
	for _, position := range order {
		period := team.Rotations[position]
		played := period.Serve.Total+period.Reception.Total+period.Attack.Total+period.Block.Total > 0
		hasRallyStats := period.ServeRallies+period.Breakpoints+period.ReceiveRallies+period.Sideouts+period.ReceptionRallies+period.ReceptionWins > 0
		if played || hasRallyStats {
			rotations = append(rotations, position)
		}
	}
	if len(rotations) == 0 {
		return append([]int{}, order...)
	}
	return rotations
}

func rotationColumnWidths(order []int) []int {
	widths := make([]int, len(order)+1)
	widths[0] = 58
	if len(order) == 0 {
		widths[0] = 250
		return widths
	}
	for i := 1; i < len(widths); i++ {
		widths[i] = 192 / len(order)
		if i == len(widths)-1 {
			widths[i] = 250 - 58 - widths[i]*(len(order)-1)
		}
	}
	return widths
}

func legendRows() []core.Row {
	entries := [][][2]string{
		{{"BP%", "Wins / served rallies"}, {"Pos%", "Reception + and # / total"}, {"Eff%", "(Kills - errors - blocked) / attacks"}, {"n", "Starting position"}},
		{{"SO%", "Wins / receiving rallies"}, {"Perf%", "Reception # / total"}, {"RecW%", "Wins / rallies with reception"}, {"n", "Starting setter"}},
		{{"Other", "Points less aces, kills, blocks"}, {"K% / Ace%", "Kills / attacks; aces / serves"}, {"Pts / Won", "Rally points / scored contacts"}, {"p", "Substituted for player p"}},
	}
	rows := make([]core.Row, 0, 1+len(entries))
	rows = append(rows, tableRow(
		[]int{250, 250, 250, 250},
		[]string{"Scoring", "Skill Results", "Efficiency", "Lineups"},
		shadeHeader, 3.5, 7.5, fontstyle.Normal,
	))
	for i, entriesRow := range entries {
		columns := make([]core.Col, 0, 8)
		for j, entry := range entriesRow {
			label := text.NewCol(65, entry[0], props.Text{
				Size: 6.7, Top: 0.5, Left: 1,
				Color: &props.Color{Red: 40, Green: 65, Blue: 80},
			})
			if j == 3 {
				label = col.New(65).Add(&lineupBadge{entry[0], lineupStyle(i)})
			}
			columns = append(columns,
				label,
				text.NewCol(185, entry[1], props.Text{Size: 5.7, Top: 0.5, Left: 0.5}),
			)
		}
		style := &props.Cell{}
		if i%2 == 0 {
			style.BackgroundColor = &stripeColor
		}
		rows = append(rows, row.New(4.1).Add(columns...).WithStyle(style))
	}
	return rows
}

func rotationValue(p TeamPeriod, metric int) string {
	switch metric {
	case 0:
		return strconv.Itoa(p.PointsFor - p.PointsAgainst)
	case 1:
		return count(p.ServeRallies)
	case 2:
		return percent(p.Breakpoints, p.ServeRallies)
	case 3:
		return percent(p.Serve.Winners, p.Serve.Total)
	case 4:
		return count(p.ReceiveRallies)
	case 5:
		return percent(p.Sideouts, p.ReceiveRallies)
	default:
		return percent(p.Reception.Perfect, p.Reception.Total)
	}
}

func attackPhaseValues(home, away SkillStats) []string {
	return []string{
		strconv.Itoa(home.Errors), strconv.Itoa(home.Blocked), percent(home.Winners, home.Total), strconv.Itoa(home.Total),
		strconv.Itoa(away.Total), percent(away.Winners, away.Total), strconv.Itoa(away.Blocked), strconv.Itoa(away.Errors),
	}
}
