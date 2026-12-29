package volleyreport

import (
	"testing"

	"github.com/johnfercher/maroto/v2/pkg/props"
)

func TestOverviewExtremes(t *testing.T) {
	t.Parallel()
	peers := []overviewMetric{{0, true, 1}, {2, true, 1}, {5, true, 1}, {5, true, 1}, {100, false, 1}}
	for _, tc := range []struct {
		name      string
		value     float64
		eligible  bool
		direction int
		want      *props.Color
	}{
		{"fewest good outcomes", 0, true, 1, &badCell},
		{"middle good outcomes", 2, true, 1, &neutralCell},
		{"most good outcomes and ties", 5, true, 1, &goodCell},
		{"most errors", 5, true, -1, &badCell},
		{"fewest errors", 0, true, -1, &goodCell},
		{"volume", 5, true, 0, &neutralCell},
		{"no opportunities", 0, false, 1, &neutralCell},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := overviewColor(tc.value, tc.eligible, tc.direction, peers); *got != *tc.want {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
	for _, peers := range [][]overviewMetric{nil, {{2, true, 1}}, {{2, true, 1}, {2, true, 1}}} {
		if got := overviewColor(2, true, 1, peers); *got != neutralCell {
			t.Fatal("totals, single rows and equal columns must be neutral")
		}
	}
}

func TestPlayerOverviewEligibility(t *testing.T) {
	t.Parallel()
	p := Player{Serve: SkillStats{Total: 20, Errors: 2, Evaluations: [7]int{2, 0, 0, 0, 14}}}
	metrics := playerOverviewMetrics(p)
	if !metrics[2].eligible || !metrics[3].eligible || !metrics[4].eligible {
		t.Fatal("80% graded serve should qualify")
	}
	if metrics[3].value != 0 {
		t.Fatal("zero aces with opportunities must remain a candidate for lowest good result")
	}
	if metrics[6].eligible || metrics[15].eligible {
		t.Fatal("absent skills must not compete for lowest good result")
	}
	p.Serve.Total = 21
	if playerOverviewMetrics(p)[4].eligible {
		t.Fatal("incomplete grading must not produce a rate comparison")
	}
	p.Serve.Total = 19
	if playerOverviewMetrics(p)[4].eligible {
		t.Fatal("small rate samples must remain neutral")
	}
	if !playerOverviewMetrics(p)[2].eligible {
		t.Fatal("observed error counts should remain comparable")
	}
}

func TestSetOverviewDirections(t *testing.T) {
	t.Parallel()
	p := TeamPeriod{Player: Player{Serve: SkillStats{Total: 20, Evaluations: [7]int{20}}}, ServeRallies: 20}
	metrics := setOverviewMetrics(p)
	if metrics[6].direction != -1 || metrics[7].direction != 1 || metrics[8].direction != 1 {
		t.Fatal("incorrect serve metric directions")
	}
	if !metrics[9].eligible || metrics[14].eligible {
		t.Fatal("rally rate opportunity eligibility is incorrect")
	}
}
