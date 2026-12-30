package volleyreport

import (
	"slices"
	"testing"
)

func TestReportValues(t *testing.T) {
	t.Parallel()
	p := Player{
		Serve:     SkillStats{Total: 10, Winners: 2, Errors: 3, Efficiency: -5},
		Reception: SkillStats{Total: 10, Positive: 7, Perfect: 3, Efficiency: -2},
		Attack:    SkillStats{Total: 10, Winners: 4, Errors: 2, Blocked: 3},
		Block:     SkillStats{Winners: 1},
	}
	want := []string{"7", "10", "3", "2", "20%", "10", "", "70%", "30%", "10", "2", "3", "4", "40%", "-10%", "1"}
	if got := playerValues(p); !slices.Equal(got, want) {
		t.Fatalf("player values = %v, want %v", got, want)
	}
	period := TeamPeriod{Player: p, PointsFor: 9, ServeRallies: 8, Breakpoints: 2, ReceiveRallies: 10, Sideouts: 7, ReceptionRallies: 8, ReceptionWins: 5}
	values := periodValues(period)
	if values[0] != "9" || values[4] != "2" || values[9] != "25%" || values[14] != "62%" || values[15] != "70%" {
		t.Fatalf("period values: %v", values)
	}
	if got := rotationValue(period, 5); got != "70%" {
		t.Fatalf("rotation SO%% = %s, want 70%%", got)
	}
	period.PointsFor = 1
	if got := periodValues(period)[4]; got != "-" {
		t.Fatalf("inconsistent point attribution must stay unavailable: %s", got)
	}
}

func TestAttackPhaseValues(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name       string
		home, away SkillStats
		want       []string
	}{
		{"no attacks", SkillStats{}, SkillStats{}, []string{"0", "0", "-", "0", "0", "-", "0", "0"}},
		{"zero outcomes", SkillStats{Total: 5}, SkillStats{Total: 10, Winners: 3, Errors: 2, Blocked: 1}, []string{"0", "0", "0%", "5", "10", "30%", "1", "2"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := attackPhaseValues(tc.home, tc.away)
			for i, want := range tc.want {
				if got[i] != want {
					t.Fatalf("column %d: got %q, want %q", i, got[i], want)
				}
			}
		})
	}
}
