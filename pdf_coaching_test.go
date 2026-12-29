package volleyreport

import (
	"strings"
	"testing"
)

func TestCoachingSignals(t *testing.T) {
	t.Parallel()
	stats := func(total, errors, good, other int) SkillStats {
		return SkillStats{Total: total, Evaluations: [7]int{errors, 0, other, 0, good}}
	}
	baseline := stats(40, 8, 20, 12)
	for _, tc := range []struct {
		name          string
		player, peers SkillStats
		want          string
	}{
		{"strength", stats(40, 4, 28, 8), baseline, "Strength signal"},
		{"training", stats(40, 16, 16, 8), baseline, "Training signal"},
		{"tradeoff", stats(40, 12, 28, 0), baseline, "Mixed signal"},
		{"similar", baseline, baseline, "Similar to peers"},
		{"few actions", stats(5, 0, 5, 0), baseline, "Small sample"},
		{"nine graded contacts", stats(9, 0, 9, 0), baseline, "Small sample"},
		{"ten graded contacts", stats(10, 0, 10, 0), baseline, "Strength signal"},
		{"nineteen graded contacts", stats(19, 0, 19, 0), baseline, "Strength signal"},
		{"nine peer contacts", baseline, stats(9, 0, 9, 0), "Small peer sample"},
		{"ten peer contacts", baseline, stats(10, 0, 10, 0), "Training signal"},
		{"missing grades", stats(100, 4, 28, 8), baseline, "Incomplete grades"},
		{"unknown peer quality", baseline, stats(100, 8, 20, 12), "Peer grades incomplete"},
		{"small peers", baseline, stats(5, 0, 5, 0), "Small peer sample"},
		{"no peers", baseline, SkillStats{}, "No peer baseline"},
		{"ungraded", SkillStats{Total: 20, Evaluations: [7]int{0, 0, 0, 0, 0, 0, 20}}, baseline, "Ungraded"},
		{"no actions", SkillStats{}, baseline, "No actions"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := coachingSignal(2, tc.player, tc.peers); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestCoachingGroupsAndReview(t *testing.T) {
	t.Parallel()
	stats := SkillStats{Total: 48, Evaluations: [7]int{2, 3, 5, 7, 11, 13, 7}}
	for skill, tc := range []struct{ good, risk int }{{27, 2}, {24, 5}, {24, 5}, {24, 5}, {24, 5}, {24, 10}, {24, 5}} {
		if got := gradeCount(stats, coachingGood[skill]); got != tc.good {
			t.Errorf("skill %d good = %d, want %d", skill, got, tc.good)
		}
		if got := gradeCount(stats, coachingRisk[skill]); got != tc.risk {
			t.Errorf("skill %d risk = %d, want %d", skill, got, tc.risk)
		}
	}
	if got := coachingRates(5, stats); got != "59% / 24%" {
		t.Fatalf("rates must exclude seven ungraded contacts: %s", got)
	}
	if got := coachingReview(5, stats); got != "Review poor set (8)" {
		t.Fatal(got)
	}
	if got := coachingReview(2, SkillStats{}); got != "No recorded actions" {
		t.Fatal(got)
	}
	if got := coachingReview(2, SkillStats{Total: 5}); !strings.Contains(got, "Grade contacts") {
		t.Fatal(got)
	}
}

func TestTeammateSkillsExcludeSelfAndUnassigned(t *testing.T) {
	t.Parallel()
	team := Team{
		Total: Player{Serve: SkillStats{Total: 100}},
		Players: []Player{
			{Number: 1, Serve: SkillStats{Total: 10, Evaluations: [7]int{2}}},
			{Number: 2, Serve: SkillStats{Total: 20, Evaluations: [7]int{3}}},
			{Number: 3, Serve: SkillStats{Total: 30, Evaluations: [7]int{4}}},
		},
	}
	got := teammateSkills(team, 1)
	if got.Serve.Total != 50 || got.Serve.Evaluations[0] != 7 {
		t.Fatalf("incorrect pooled peer denominator: %+v", got.Serve)
	}
}

func TestUngradedLabel(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		stats SkillStats
		want  string
	}{
		{SkillStats{}, ""},
		{SkillStats{Total: 10, Evaluations: [7]int{2, 0, 0, 0, 8}}, ""},
		{SkillStats{Total: 10, Evaluations: [7]int{2, 0, 0, 0, 5, 0, 3}}, "3 ungraded"},
	} {
		if got := ungradedLabel(tc.stats); got != tc.want {
			t.Fatalf("got %q, want %q", got, tc.want)
		}
	}
}
