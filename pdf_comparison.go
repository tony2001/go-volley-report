package volleyreport

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/johnfercher/go-tree/node"
	"github.com/johnfercher/maroto/v2/pkg/components/col"
	"github.com/johnfercher/maroto/v2/pkg/components/page"
	"github.com/johnfercher/maroto/v2/pkg/components/row"
	"github.com/johnfercher/maroto/v2/pkg/components/text"
	"github.com/johnfercher/maroto/v2/pkg/consts/align"
	"github.com/johnfercher/maroto/v2/pkg/consts/fontstyle"
	"github.com/johnfercher/maroto/v2/pkg/consts/linestyle"
	"github.com/johnfercher/maroto/v2/pkg/consts/orientation"
	"github.com/johnfercher/maroto/v2/pkg/core"
	"github.com/johnfercher/maroto/v2/pkg/core/entity"
	"github.com/johnfercher/maroto/v2/pkg/props"
)

type observedRate struct {
	Events, Attempts int
}

func (r observedRate) valid() bool {
	return r.Attempts > 0 && r.Events >= 0 && r.Events <= r.Attempts
}

func (r observedRate) String() string {
	if r.Attempts == 0 && r.Events == 0 {
		return "No attempts"
	}
	if !r.valid() {
		return "Invalid counts"
	}
	return fmt.Sprintf("%d/%d (%s)", r.Events, r.Attempts, percent(r.Events, r.Attempts))
}

type comparisonMetric struct {
	Name, Denominator string
	Rates             [2]observedRate
}

func matchComparison(s *Summary) []comparisonMetric {
	metrics := []comparisonMetric{
		{Name: "Sideout wins", Denominator: "receiving rallies"},
		{Name: "Breakpoint wins", Denominator: "served rallies"},
		{Name: "Attack kills", Denominator: "attack contacts"},
		{Name: "Attack errors or blocked", Denominator: "attack contacts"},
		{Name: "Service aces", Denominator: "serve contacts"},
		{Name: "Service errors", Denominator: "serve contacts"},
		{Name: "Positive or perfect reception", Denominator: "reception contacts"},
		{Name: "Perfect reception", Denominator: "reception contacts"},
	}
	for team, t := range s.Teams {
		var rallies TeamPeriod
		for _, period := range t.Sets {
			if period != nil {
				addPeriod(&rallies, *period)
			}
		}
		p := t.Total
		rates := []observedRate{
			{rallies.Sideouts, rallies.ReceiveRallies}, {rallies.Breakpoints, rallies.ServeRallies},
			{p.Attack.Winners, p.Attack.Total}, {p.Attack.Errors + p.Attack.Blocked, p.Attack.Total},
			{p.Serve.Winners, p.Serve.Total}, {p.Serve.Errors, p.Serve.Total},
			{p.Reception.Positive, p.Reception.Total}, {p.Reception.Perfect, p.Reception.Total},
		}
		for i, rate := range rates {
			metrics[i].Rates[team] = rate
		}
	}
	return metrics
}

func reportPeriod(s *Summary) string {
	date := s.Metadata.Date
	if date == "" {
		date = "date not recorded"
	}
	sets := make([]string, 0, len(s.Sets))
	for _, set := range s.Sets {
		sets = append(sets, strconv.Itoa(set.Number))
	}
	scope := "no recorded sets"
	if len(sets) > 0 {
		scope = "sets " + strings.Join(sets, ", ")
	}
	context := s.Teams[0].Name + " vs " + s.Teams[1].Name
	return context + " | " + date + " | " + scope
}

func addComparisonPage(m core.Maroto, s *Summary) {
	rows := []core.Row{
		text.NewAutoRow("Observed team rates", props.Text{Size: 16, Style: fontstyle.Bold}),
		text.NewAutoRow(reportPeriod(s), props.Text{Size: 8}),
		text.NewAutoRow("How do recorded outcomes compare across the reported sets?", props.Text{Size: 9}),
		row.New(2),
	}
	rows = append(rows, reportScopeRows(s)...)
	var missing []string
	for _, team := range s.Teams {
		graded, total := evaluationTotals(team.Total)
		if total > graded {
			missing = append(missing, fmt.Sprintf("%s: %d ungraded", team.Name, total-graded))
		}
	}
	if len(missing) > 0 {
		rows = append(rows, text.NewAutoRow(strings.Join(missing, "; "), props.Text{Size: 8}), row.New(2))
	}
	rows = append(rows, row.New(6).Add(
		text.NewCol(500, "Upper blue bar: "+s.Teams[0].Name, props.Text{Size: 8, Color: &comparisonColors[0]}),
		text.NewCol(500, "Lower orange bar: "+s.Teams[1].Name, props.Text{Size: 8, Color: &comparisonColors[1]}),
	))
	widths := []int{300, 200, 300, 200}
	rows = append(rows,
		tableRow(widths, []string{"Outcome / denominator", "Home events/attempts", "Observed rate", "Away events/attempts"}, shadeHeader, 6, 8, fontstyle.Bold),
		row.New(5).Add(col.New(300), col.New(200), col.New(300).Add(&comparisonBars{Axis: true}), col.New(200)),
	)
	for i, metric := range matchComparison(s) {
		r := tableRow(widths, []string{metric.Name + " / " + metric.Denominator, metric.Rates[0].String(), "", metric.Rates[1].String()}, alternatingShade(i+1), 11, 8, fontstyle.Normal)
		r.GetColumns()[2].Add(&comparisonBars{Rates: metric.Rates})
		rows = append(rows, r)
	}
	rows = append(rows, row.New(2),
		text.NewAutoRow("One bar = one team's pooled rate. Every eligible contact or rally has equal weight; this is not an average of set percentages.", props.Text{Size: 7, Bottom: .75}),
		text.NewAutoRow("Descriptive match rates. Sampling uncertainty is not estimated; contacts within rallies may be dependent.", props.Text{Size: 7}),
		row.New(3),
	)
	coverageHeader := false
	for i, skill := range allSkills(s.Teams[0].Total) {
		home := ungradedLabel(skill.stats)
		away := ungradedLabel(allSkills(s.Teams[1].Total)[i].stats)
		if home == "" && away == "" {
			continue
		}
		if !coverageHeader {
			rows = append(rows, tableRow([]int{200, 400, 400}, []string{"Ungraded contacts", s.Teams[0].Name, s.Teams[1].Name}, shadeHeader, 7, 8, fontstyle.Bold))
			coverageHeader = true
		}
		rows = append(rows, tableRow([]int{200, 400, 400}, []string{skill.name, home, away}, alternatingShade(i+1), 5, 8, fontstyle.Normal))
	}
	rows = append(rows,
		row.New(2),
		text.NewAutoRow("Skill denominators include ungraded contacts. Their outcomes are unknown; grade coverage limits performance comparisons.", props.Text{Size: 7, Bottom: .75}),
		text.NewAutoRow("Rally rates require a completed single-point rally and a recorded serve. Score jumps and unfinished rallies are excluded.", props.Text{Size: 7, Bottom: .75}),
		text.NewAutoRow("Unfiltered skill totals also retain contacts without a valid set number. Unknown-player contacts remain in team totals.", props.Text{Size: 7}),
		row.New(2),
		text.NewAutoRow("Source: supplied DVW scouting records. Reproduce with the same input, set filter, and report mode.", props.Text{Size: 7}),
	)
	m.AddPages(page.New().Add(rows...))
}

var comparisonColors = [2]props.Color{{Red: 35, Green: 105, Blue: 150}, {Red: 190, Green: 100, Blue: 20}}

// comparisonBars draws both observed rates against a shared 0..100% axis.
// A missing denominator has no bar; an observed zero has a short colored tick.
type comparisonBars struct {
	Rates [2]observedRate
	Axis  bool
}

func (*comparisonBars) SetConfig(_ *entity.Config) {}

func (*comparisonBars) GetStructure() *node.Node[core.Structure] {
	return node.New(core.Structure{Type: "observed_rate_comparison"})
}

func (*comparisonBars) GetHeight(_ core.Provider, _ *entity.Cell) float64 { return 0 }

func (b *comparisonBars) Render(provider core.Provider, cell *entity.Cell) {
	track := entity.Cell{X: cell.X + 3, Y: cell.Y + 1, Width: cell.Width - 6, Height: cell.Height - 2}
	grid := props.Color{Red: 212, Green: 220, Blue: 225}
	for tick := 0; tick <= 100; tick += 25 {
		if b.Axis {
			label := entity.Cell{X: track.X + track.Width*float64(tick)/100 - 3, Y: cell.Y, Width: 6, Height: cell.Height}
			provider.AddText(strconv.Itoa(tick)+"%", &label, &props.Text{Family: "report", Size: 6, Align: align.Center})
			continue
		}
		provider.AddLine(&track, &props.Line{Color: &grid, Thickness: 0.1, Style: linestyle.Solid, Orientation: orientation.Vertical, OffsetPercent: float64(tick), SizePercent: 100})
	}
	if b.Axis {
		return
	}
	for i, rate := range b.Rates {
		if !rate.valid() {
			continue
		}
		y := cell.Y + 3 + float64(i)*4
		if rate.Events == 0 {
			zero := entity.Cell{X: track.X, Y: y - 0.8, Width: 0, Height: 1.6}
			provider.AddLine(&zero, &props.Line{Color: &comparisonColors[i], Thickness: 0.5, Style: linestyle.Solid, Orientation: orientation.Vertical, SizePercent: 100})
			continue
		}
		bar := entity.Cell{X: track.X, Y: y, Width: track.Width * float64(rate.Events) / float64(rate.Attempts), Height: 0}
		provider.AddLine(&bar, &props.Line{Color: &comparisonColors[i], Thickness: 1.4, Style: linestyle.Solid, SizePercent: 100})
	}
}

func evaluationTotals(p Player) (graded, contacts int) {
	for _, skill := range allSkills(p) {
		contacts += skill.stats.Total
		for _, n := range skill.stats.Evaluations[:6] {
			graded += n
		}
	}
	return graded, contacts
}
