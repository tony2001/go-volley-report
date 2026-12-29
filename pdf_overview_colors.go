package volleyreport

import (
	"math"
	"strconv"
	"strings"

	"github.com/johnfercher/maroto/v2/pkg/components/text"
	"github.com/johnfercher/maroto/v2/pkg/consts/align"
	"github.com/johnfercher/maroto/v2/pkg/consts/border"
	"github.com/johnfercher/maroto/v2/pkg/core"
	"github.com/johnfercher/maroto/v2/pkg/props"
)

var (
	goodCell    = props.Color{Red: 220, Green: 239, Blue: 226}
	badCell     = props.Color{Red: 250, Green: 220, Blue: 220}
	neutralCell = props.Color{Red: 237, Green: 237, Blue: 237}
)

// Highlight only distinct column extremes among eligible rows. Equal columns,
// missing skills, volume and totals remain neutral. Ties share the highlight.
func overviewColor(value float64, eligible bool, direction int, peers []overviewMetric) *props.Color {
	if !eligible || direction == 0 {
		return &neutralCell
	}
	low, high, n := value, value, 0
	for _, peer := range peers {
		if !peer.eligible {
			continue
		}
		low = math.Min(low, peer.value)
		high = math.Max(high, peer.value)
		n++
	}
	if n < 2 || high-low < 1e-9 {
		return &neutralCell
	}
	if (direction > 0 && value == high) || (direction < 0 && value == low) {
		return &goodCell
	}
	if (direction > 0 && value == low) || (direction < 0 && value == high) {
		return &badCell
	}
	return &neutralCell
}

type overviewMetric struct {
	value     float64
	eligible  bool
	direction int
}

// Keep each value beside its direction and eligibility, rather than maintaining
// parallel arrays of column metadata. Values use the same rounding as the PDF.
func newOverviewMetric(value string, direction, attempts int, coverage bool) overviewMetric {
	n, _ := strconv.ParseFloat(strings.TrimSuffix(value, "%"), 64)
	eligible := direction != 0 && attempts > 0 && coverage && value != "-"
	if strings.HasSuffix(value, "%") {
		eligible = eligible && attempts >= 20
	}
	return overviewMetric{value: n, eligible: eligible, direction: direction}
}

func skillOverviewMetrics(stats SkillStats, values []string, directions []int) []overviewMetric {
	metrics := make([]overviewMetric, len(values))
	for i, value := range values {
		metrics[i] = newOverviewMetric(value, directions[i], stats.Total, gradeCoverage(stats))
	}
	return metrics
}

func metricHighlights(metrics []overviewMetric, peers [][]overviewMetric) []*props.Color {
	colors := make([]*props.Color, len(metrics))
	for i, metric := range metrics {
		column := make([]overviewMetric, len(peers))
		for j := range peers {
			column[j] = peers[j][i]
		}
		colors[i] = overviewColor(metric.value, metric.eligible, metric.direction, column)
	}
	return colors
}

func colorOverviewRow(r core.Row, offset int, metrics []overviewMetric, peers [][]overviewMetric, values []string, size float64) {
	for i, shade := range metricHighlights(metrics, peers) {
		c := r.GetColumns()[offset+i]
		c.WithStyle(&props.Cell{BackgroundColor: shade, BorderType: border.Right, BorderColor: &props.Color{Red: 200, Green: 200, Blue: 200}, BorderThickness: .1})
		if values[i] == "" && shade != &neutralCell {
			c.Add(text.New("0", props.Text{Size: size, Top: .25, Align: align.Center}))
		}
	}
}

func playerOverviewMetrics(p Player) []overviewMetric {
	values := playerValues(p)
	var scoring SkillStats
	for _, stats := range []SkillStats{p.Serve, p.Attack, p.Block} {
		addSkill(&scoring, stats)
	}
	metrics := skillOverviewMetrics(scoring, values[:1], []int{1})
	metrics = append(metrics, skillOverviewMetrics(p.Serve, values[1:5], []int{0, -1, 1, 1})...)
	metrics = append(metrics, skillOverviewMetrics(p.Reception, values[5:9], []int{0, -1, 1, 1})...)
	metrics = append(metrics, skillOverviewMetrics(p.Attack, values[9:15], []int{0, -1, -1, 1, 1, 1})...)
	return append(metrics, skillOverviewMetrics(p.Block, values[15:], []int{1})...)
}

func setOverviewMetrics(p TeamPeriod) []overviewMetric {
	values := periodValues(p)
	player := playerOverviewMetrics(p.Player)
	metrics := []overviewMetric{
		newOverviewMetric(values[0], 1, p.ServeRallies+p.ReceiveRallies, true),
		player[3],  // Aces.
		player[12], // Attack kills.
		player[15], // Block kills.
		{},         // Other points have no performance direction.
	}
	metrics = append(metrics, player[1:5]...)
	metrics = append(metrics, newOverviewMetric(values[9], 1, p.ServeRallies, true))
	metrics = append(metrics, player[5:9]...)
	metrics = append(metrics, newOverviewMetric(values[14], 1, p.ReceptionRallies, true), newOverviewMetric(values[15], 1, p.ReceiveRallies, true))
	metrics = append(metrics, player[9:15]...)
	return append(metrics, player[15])
}
