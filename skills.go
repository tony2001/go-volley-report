package volleyreport

import (
	"fmt"
	"slices"
	"strings"
)

type playerSkill struct {
	name  string
	stats SkillStats
}

func allSkills(p Player) []playerSkill {
	return []playerSkill{{"Serve", p.Serve}, {"Reception", p.Reception}, {"Attack", p.Attack}, {"Block", p.Block}, {"Dig", p.Dig}, {"Set", p.Set}, {"Freeball", p.Freeball}}
}

type actionOutcome struct {
	label  string
	grades []int
}

// Grades index =, /, -, !, +, #, and ungraded contacts in SkillStats.
// Equivalent evaluations share a named outcome; each contact is counted once.
var skillOutcomes = [][]actionOutcome{
	{{"Ace", []int{5}}, {"No opponent attack", []int{1}}, {"Limited opponent attack", []int{4}}, {"No first tempo", []int{3}}, {"Opponent free attack", []int{2}}, {"Service error", []int{0}}, {"Ungraded", []int{6}}},
	{{"Perfect pass", []int{5}}, {"Attack available", []int{4}}, {"No first tempo", []int{3}}, {"Limited attack", []int{2}}, {"No attack", []int{1}}, {"Reception error", []int{0}}, {"Ungraded", []int{6}}},
	{{"Kill", []int{5}}, {"Good attack", []int{4}}, {"Blocked for reattack", []int{3}}, {"Easily dug", []int{2}}, {"Blocked", []int{1}}, {"Attack error", []int{0}}, {"Ungraded", []int{6}}},
	{{"Kill", []int{5}}, {"Block touch", []int{4}}, {"Opponent replays", []int{2, 3}}, {"Invasion", []int{1}}, {"Block error", []int{0}}, {"Ungraded", []int{6}}},
	{{"Perfect dig", []int{5}}, {"Good dig", []int{4}}, {"No first tempo", []int{3}}, {"No structured attack", []int{2}}, {"Directly over net", []int{1}}, {"Dig error", []int{0}}, {"Ungraded", []int{6}}},
	{{"Perfect set", []int{5}}, {"Positive set", []int{4}}, {"OK set", []int{3}}, {"Poor set", []int{1, 2}}, {"Set error", []int{0}}, {"Ungraded", []int{6}}},
	{{"Perfect freeball", []int{5}}, {"Good freeball", []int{4}}, {"No first tempo", []int{3}}, {"High set only", []int{2}}, {"Poor freeball", []int{1}}, {"Freeball error", []int{0}}, {"Ungraded", []int{6}}},
}

// Coaching groups use the decoded outcomes, rather than a cross-skill rating.
var coachingGood = [][]int{{1, 4, 5}, {4, 5}, {4, 5}, {4, 5}, {4, 5}, {4, 5}, {4, 5}}
var coachingRisk = [][]int{{0}, {0, 1}, {0, 1}, {0, 1}, {0, 1}, {0, 1, 2}, {0, 1}}

func gradeCount(s SkillStats, grades []int) int {
	n := 0
	for _, grade := range grades {
		n += s.Evaluations[grade]
	}
	return n
}

func gradedContacts(s SkillStats) int {
	n := 0
	for _, count := range s.Evaluations[:6] {
		n += count
	}
	return n
}

func ungradedLabel(stats SkillStats) string {
	if n := stats.Total - gradedContacts(stats); n > 0 {
		return fmt.Sprintf("%d ungraded", n)
	}
	return ""
}

func gradeCoverage(s SkillStats) bool {
	return s.Total > 0 && gradedContacts(s)*5 >= s.Total*4
}

func (o actionOutcome) direction(skill int) int {
	for _, grade := range o.grades {
		if slices.Contains(coachingGood[skill], grade) {
			return 1
		}
		if slices.Contains(coachingRisk[skill], grade) {
			return -1
		}
	}
	return 0
}

func outcomeLabel(skill, grade int) string {
	for _, outcome := range skillOutcomes[skill] {
		if slices.Contains(outcome.grades, grade) {
			return outcome.label
		}
	}
	return ""
}

func outcomeNames(skill, direction int) string {
	var names []string
	for _, outcome := range skillOutcomes[skill] {
		if outcome.direction(skill) == direction {
			names = append(names, strings.ToLower(outcome.label))
		}
	}
	return strings.Join(names, ", ")
}
