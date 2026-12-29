package volleyreport

import "strconv"

func periodPlayer(p PlayerPeriod) Player {
	return Player{Serve: p.Serve, Reception: p.Reception, Attack: p.Attack, Block: p.Block, Dig: p.Dig, Set: p.Set, Freeball: p.Freeball}
}

func otherSkillMetrics(p PlayerPeriod) []overviewMetric {
	var metrics []overviewMetric
	for _, stats := range []SkillStats{p.Dig, p.Set, p.Freeball} {
		metrics = append(metrics, skillOverviewMetrics(stats,
			[]string{strconv.Itoa(stats.Total), strconv.Itoa(stats.Positive), strconv.Itoa(stats.Errors)},
			[]int{0, 1, -1},
		)...)
	}
	return metrics
}

func playerRallyValues(s RallyStats) []string {
	return []string{strconv.Itoa(s.ServeRallies), strconv.Itoa(s.Breakpoints), percent(s.Breakpoints, s.ServeRallies), strconv.Itoa(s.ReceptionRallies), strconv.Itoa(s.ReceptionWins), percent(s.ReceptionWins, s.ReceptionRallies)}
}

func playerRallyMetrics(s RallyStats) []overviewMetric {
	values := playerRallyValues(s)
	return []overviewMetric{
		{}, newOverviewMetric(values[1], 1, s.ServeRallies, true), newOverviewMetric(values[2], 1, s.ServeRallies, true),
		{}, newOverviewMetric(values[4], 1, s.ReceptionRallies, true), newOverviewMetric(values[5], 1, s.ReceptionRallies, true),
	}
}
