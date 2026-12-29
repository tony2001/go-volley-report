package volleyreport

import (
	"bytes"
	"image/png"
	"os/exec"
	"strings"
	"testing"
)

func TestObservedRate(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		rate  observedRate
		want  string
		valid bool
	}{
		{name: "positive", rate: observedRate{3, 10}, want: "3/10 (30%)", valid: true},
		{name: "observed zero", rate: observedRate{0, 10}, want: "0/10 (0%)", valid: true},
		{name: "no attempts", rate: observedRate{}, want: "No attempts"},
		{name: "missing denominator", rate: observedRate{1, 0}, want: "Invalid counts"},
		{name: "too many outcomes", rate: observedRate{11, 10}, want: "Invalid counts"},
		{name: "negative outcomes", rate: observedRate{-1, 10}, want: "Invalid counts"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if tc.rate.valid() != tc.valid || tc.rate.String() != tc.want {
				t.Fatalf("got %q, valid=%t; want %q, valid=%t", tc.rate.String(), tc.rate.valid(), tc.want, tc.valid)
			}
		})
	}
}

func TestMatchComparisonPoolsOpportunities(t *testing.T) {
	t.Parallel()
	s := &Summary{}
	s.Teams[0].Sets = map[int]*TeamPeriod{
		1: {Sideouts: 2, ReceiveRallies: 3, Breakpoints: 1, ServeRallies: 2},
		2: {Sideouts: 0, ReceiveRallies: 1, Breakpoints: 3, ServeRallies: 4},
		3: nil,
	}
	s.Teams[0].Total = Player{
		Attack:    SkillStats{Total: 10, Winners: 4, Errors: 2, Blocked: 1},
		Serve:     SkillStats{Total: 8, Winners: 1, Errors: 2},
		Reception: SkillStats{Total: 6, Positive: 3, Perfect: 1},
	}
	// Team totals are authoritative, including contacts by unknown players.
	s.Teams[0].Players = []Player{{Attack: SkillStats{Total: 8, Winners: 3}}}
	metrics := matchComparison(s)
	want := []observedRate{{2, 4}, {4, 6}, {4, 10}, {3, 10}, {1, 8}, {2, 8}, {3, 6}, {1, 6}}
	for i, metric := range metrics {
		if metric.Rates[0] != want[i] {
			t.Errorf("%s = %+v, want %+v", metric.Name, metric.Rates[0], want[i])
		}
		if metric.Rates[1].valid() {
			t.Errorf("%s invented away opportunities", metric.Name)
		}
	}
	if metrics[0].Rates[0].String() != "2/4 (50%)" {
		t.Fatal("sideout must pool rallies, not average set percentages")
	}
}

func TestComparisonPDFContextAndCoverage(t *testing.T) {
	t.Parallel()
	tool, err := exec.LookPath("pdftotext")
	if err != nil {
		t.Skip("pdftotext is unavailable")
	}
	s, err := AnalyzeSets(analysisFixture(t), []int{1})
	if err != nil {
		t.Fatal(err)
	}
	s.Metadata.Date = "02/12/2026"
	s.Teams[0].Total.Attack = SkillStats{Total: 10, Winners: 2, Evaluations: [7]int{0, 0, 0, 0, 0, 2, 8}}
	var pdf bytes.Buffer
	if err := WritePDFWithReport(&pdf, s, ReportDefault); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(tool, "-raw", "-", "-")
	cmd.Stdin = &pdf
	output, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	content := strings.Join(strings.Fields(string(output)), " ")
	for _, label := range []string{"Observed team rates", "Home vs Away | 02/12/2026 | sets 1", "Upper blue bar: Home", "Lower orange bar: Away", "0%", "100%", "2/10 (20%)", "8 ungraded", "Sampling uncertainty is not estimated", "same input, set filter, and report mode"} {
		if !strings.Contains(content, label) {
			t.Errorf("missing figure context %q", label)
		}
	}
}

func TestScoreChartsUseSharedLeadScale(t *testing.T) {
	t.Parallel()
	s := &Summary{Sets: []SetInfo{{Number: 1}}, Scores: []Score{{Set: 1, Home: 4}}}
	auto, err := scoreChart(s)
	if err != nil {
		t.Fatal(err)
	}
	shared, err := scoreChartWithScale(s, 1, 8)
	if err != nil {
		t.Fatal(err)
	}
	a, err := png.Decode(bytes.NewReader(auto))
	if err != nil {
		t.Fatal(err)
	}
	b, err := png.Decode(bytes.NewReader(shared))
	if err != nil {
		t.Fatal(err)
	}
	if a.At(200, 120) == b.At(200, 120) {
		t.Fatal("a four-point lead must occupy less height on the shared eight-point scale")
	}
	if scoreChartMaximum(&Summary{Scores: []Score{{Home: 9}}}) != 12 {
		t.Fatal("lead axis must cover every recorded score")
	}
}

func TestPlayerRatesShowOwnAndTeamOpportunities(t *testing.T) {
	t.Parallel()
	tool, err := exec.LookPath("pdftotext")
	if err != nil {
		t.Skip("pdftotext is unavailable")
	}
	s, err := AnalyzeSets(analysisFixture(t), []int{1})
	if err != nil {
		t.Fatal(err)
	}
	s.Teams[0].Players[0].Attack = SkillStats{Total: 2, Winners: 1}
	s.Teams[0].Total.Attack = SkillStats{Total: 10, Winners: 2}
	var pdf bytes.Buffer
	if err := WritePDFWithReport(&pdf, s, ReportPlayers); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(tool, "-raw", "-", "-")
	cmd.Stdin = &pdf
	output, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	content := strings.Join(strings.Fields(string(output)), " ")
	for _, label := range []string{"P 1/2 (50%)", "T 2/10 (20%)", "team including this player", "events/attempts (rate)"} {
		if !strings.Contains(content, label) {
			t.Errorf("missing player comparison context %q", label)
		}
	}
}
