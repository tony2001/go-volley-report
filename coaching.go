package volleyreport

import (
	"fmt"
	"math"
	"strings"
)

// Only named teammates supply the baseline; unknown-player contacts are excluded.
func teammateSkills(team Team, number int) Player {
	var result Player
	for _, player := range team.Players {
		if player.Number == number {
			continue
		}
		dst := []*SkillStats{&result.Serve, &result.Reception, &result.Attack, &result.Block, &result.Dig, &result.Set, &result.Freeball}
		for i, skill := range allSkills(player) {
			addSkill(dst[i], skill.stats)
		}
	}
	return result
}

func coachingSignal(skill int, player, peers SkillStats) string {
	n, other := gradedContacts(player), gradedContacts(peers)
	switch {
	case player.Total == 0:
		return "No actions"
	case n == 0:
		return "Ungraded"
	case n*5 < player.Total*4:
		return "Incomplete grades"
	case n < 10:
		return "Small sample"
	case other == 0:
		return "No peer baseline"
	case other*5 < peers.Total*4:
		return "Peer grades incomplete"
	case other < 10:
		return "Small peer sample"
	}
	good := float64(gradeCount(player, coachingGood[skill]))/float64(n) - float64(gradeCount(peers, coachingGood[skill]))/float64(other)
	risk := float64(gradeCount(player, coachingRisk[skill]))/float64(n) - float64(gradeCount(peers, coachingRisk[skill]))/float64(other)
	switch {
	case good >= .10-1e-9 && risk <= 1e-9:
		return "Strength signal"
	case risk >= .10-1e-9 && good <= 1e-9:
		return "Training signal"
	case math.Abs(good) >= .10-1e-9 || math.Abs(risk) >= .10-1e-9:
		return "Mixed signal"
	default:
		return "Similar to peers"
	}
}

func coachingRates(skill int, stats SkillStats) string {
	n := gradedContacts(stats)
	if n == 0 {
		return "- / -"
	}
	return percent(gradeCount(stats, coachingGood[skill]), n) + " / " + percent(gradeCount(stats, coachingRisk[skill]), n)
}

func coachingReview(skill int, stats SkillStats) string {
	if stats.Total == 0 {
		return "No recorded actions"
	}
	if gradedContacts(stats) == 0 {
		return "Grade contacts before evaluating"
	}
	label, count := "", 0
	for _, outcome := range skillOutcomes[skill] {
		if outcome.direction(skill) != -1 {
			continue
		}
		n := gradeCount(stats, outcome.grades)
		if n > count {
			label, count = outcome.label, n
		}
	}
	if count == 0 {
		return "No risk outcomes recorded"
	}
	return fmt.Sprintf("Review %s (%d)", strings.ToLower(label), count)
}
