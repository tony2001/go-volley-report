package volleyreport

import "testing"

func TestPlayerCardHighlightsCompareTeammates(t *testing.T) {
	t.Parallel()
	team := Team{Players: []Player{
		{Number: 1, Attack: SkillStats{Total: 10, Evaluations: [7]int{4, 0, 0, 0, 0, 6}}},
		{Number: 2, Attack: SkillStats{Total: 10, Evaluations: [7]int{1, 0, 0, 0, 0, 9}}},
		{Number: 3},
	}}
	highlights := teamActionHighlights(team)
	first, second, unused := highlights[1], highlights[2], highlights[3]
	if first[2][2] != &badCell || first[2][7] != &badCell {
		t.Fatal("fewest kills and most errors should be red")
	}
	if second[2][2] != &goodCell || second[2][7] != &goodCell {
		t.Fatal("most kills and fewest errors should be green")
	}
	for _, skill := range unused {
		for _, color := range skill {
			if color != &neutralCell {
				t.Fatal("unused skill received a highlight")
			}
		}
	}
}

func TestPlayerSetHighlights(t *testing.T) {
	t.Parallel()
	periods := []PlayerPeriod{
		{Dig: SkillStats{Total: 10, Positive: 8, Errors: 0, Evaluations: [7]int{0, 0, 2, 0, 8}}},
		{Dig: SkillStats{Total: 10, Positive: 3, Errors: 4, Evaluations: [7]int{4, 0, 3, 0, 3}}},
		{},
	}
	metrics := [][]overviewMetric{otherSkillMetrics(periods[0]), otherSkillMetrics(periods[1]), otherSkillMetrics(periods[2])}
	for _, col := range []int{1, 2} {
		peers := []overviewMetric{metrics[0][col], metrics[1][col], metrics[2][col]}
		if got := overviewColor(metrics[0][col].value, metrics[0][col].eligible, metrics[0][col].direction, peers); got != &goodCell {
			t.Fatal("best dig set should be green")
		}
		if got := overviewColor(metrics[1][col].value, metrics[1][col].eligible, metrics[1][col].direction, peers); got != &badCell {
			t.Fatal("worst dig set should be red")
		}
	}
	low := playerRallyMetrics(RallyStats{ServeRallies: 3, Breakpoints: 3})
	if low[0].eligible || low[2].eligible || !low[1].eligible {
		t.Fatal("volume and small-sample rates should stay neutral; observed counts remain eligible")
	}
}
