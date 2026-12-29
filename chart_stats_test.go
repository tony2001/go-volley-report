package volleyreport

import (
	"image"
	"image/color"
	"math"
	"testing"
)

func TestPerformanceColor(t *testing.T) {
	t.Parallel()
	neutral := color.RGBA{32, 32, 32, 255}
	red := color.RGBA{128, 0, 0, 255}
	green := color.RGBA{0, 128, 0, 255}
	for _, tc := range []struct {
		name           string
		n, total, side int
		low, high      float64
		want           color.RGBA
	}{
		{"no attempts", 0, 0, 0, 0.4, 0.6, neutral},
		{"small sample", 2, 2, 0, 0.4, 0.6, neutral},
		{"three failures", 0, 3, 0, 0.4, 0.6, red},
		{"three successes", 3, 3, 0, 0.4, 0.6, green},
		{"three errors", 3, 3, -1, 0.4, 0.35, red},
		{"zero aces is neutral", 0, 10, 1, 0.4, 0.3, neutral},
		{"zero errors is neutral", 0, 10, -1, 0.4, 0.35, neutral},
		{"strong sideout", 7, 11, 0, 0.4, 0.6, green},
		{"weak breakpoint", 3, 9, 0, 0.4, 0.6, red},
		{"attack threshold differs", 3, 9, 0, 0.3, 0.6, neutral},
		{"aces above threshold", 4, 10, 1, 0.4, 0.3, green},
		{"blocks above threshold", 3, 10, 1, 0.4, 0.25, green},
		{"high error rate", 4, 10, -1, 0.4, 0.35, red},
		{"exact threshold", 3, 5, 0, 0.4, 0.6, neutral},
		{"invalid counts", 5, 4, 0, 0.4, 0.6, neutral},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := performanceColor(tc.n, tc.total, tc.side, tc.low, tc.high); got != tc.want {
				t.Fatalf("got %v; want %v", got, tc.want)
			}
		})
	}
}

func TestProportionIntervalWidth(t *testing.T) {
	t.Parallel()
	// Reference values from R stats::prop.test with its default 95% interval.
	for _, tc := range []struct {
		name     string
		n, total int
		want     float64
	}{
		{"zero of four", 0, 4, 0.604226965517221},
		{"two of four", 2, 4, 0.699922021695701},
		{"four of four", 4, 4, 0.604226965517221},
		{"three of seven", 3, 7, 0.679545295131962},
		{"seven of eleven", 7, 11, 0.560212877871897},
		{"zero of twenty", 0, 20, 0.200453345013487},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := proportionIntervalWidth(tc.n, tc.total); math.Abs(got-tc.want) > 1e-12 {
				t.Fatalf("got %.15f; want %.15f", got, tc.want)
			}
		})
	}
}

func TestPlaceChartMarksPriorityAndSeparation(t *testing.T) {
	t.Parallel()
	marks := []chartMark{
		{point: image.Pt(200, 200), team: 0, kind: "block"},
		{point: image.Pt(200, 200), team: 0, kind: "error"},
		{point: image.Pt(200, 200), team: 0, kind: "ace"},
		{point: image.Pt(200, 200), team: 0, kind: "timeout"},
	}
	placed := placeChartMarks(marks, 90, 1890, 25, 435)
	wantOrder := []string{"timeout", "ace", "error", "block"}
	for i, mark := range placed {
		if mark.kind != wantOrder[i] {
			t.Fatalf("mark %d kind = %q; want %q", i, mark.kind, wantOrder[i])
		}
		for j := range i {
			if chartMarkCollision(mark.point.X, mark.point.Y, placed[:i]) {
				t.Fatalf("marks %q and %q overlap", mark.kind, placed[j].kind)
			}
		}
	}
}

func TestChartMarksKeepPointPositions(t *testing.T) {
	t.Parallel()
	marks := []chartMark{
		{point: image.Pt(200, 200), team: 0, kind: "ace"},
		{point: image.Pt(200, 200), team: 0, kind: "error"},
		{point: image.Pt(200, 200), team: 0, kind: "block"},
	}
	for _, mark := range placeChartMarks(marks, 90, 1890, 25, 435) {
		if mark.point.X != 200 {
			t.Fatalf("event moved to another point: %+v", mark)
		}
	}
}
