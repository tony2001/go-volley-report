package volleyreport

import (
	"os"
	"testing"

	dvw "github.com/tony2001/godvw"
)

func TestAnalyzeRallyStatistics(t *testing.T) {
	t.Parallel()
	f := dvw.NewFile()
	f.Section(dvw.SectionTeams).Lines = []dvw.Line{{Text: "1;Home;1;Coach;Assistant;"}, {Text: "2;Away;0;;;"}}
	f.Section(dvw.SectionSet).Lines = []dvw.Line{{Text: "True;;;;25-20;22;"}, {Text: "True;;;;;;"}}
	rows := []dvw.ScoutRecord{}
	add := func(code, home, away string) {
		rows = append(rows, dvw.ScoutRecord{Code: code, SetNumber: "1", HomeSetterPosition: home, VisitingSetterPosition: away})
	}
	// The ace has no receiving-team contact. Both pre-serve rotations must count.
	add("*01SQ#", "1", "6")
	add("*p01:00", "1", "5")
	add("*01SQ+", "1", "6")
	add("a02RH+", "1", "6")
	add("a02AH#", "1", "6")
	add("ap01:01", "6", "6")
	add("a02SQ+", "6", "6")
	add("*01RH-", "6", "6")
	add("*01AH+", "6", "6")
	add("a02AH+", "6", "6")
	add("*01AH#", "6", "6")
	add("*p02:01", "6", "5")
	// End markers for a future set must not create phantom set columns.
	rows = append(rows, dvw.ScoutRecord{Code: "**2set", SetNumber: "2"})
	if err := f.Section(dvw.SectionScout).SetScoutRecords(rows); err != nil {
		t.Fatal(err)
	}
	s, err := Analyze(f)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Sets) != 1 || s.Sets[0].FirstServe != 0 || s.Sets[0].Duration != "22" {
		t.Fatalf("set metadata: %+v", s.Sets)
	}
	if len(s.ChartEvents) != 1 || s.ChartEvents[0] != (ChartEvent{Set: 1, AfterPoint: 0, Team: 0, Kind: "ace"}) {
		t.Fatalf("chart events: %+v", s.ChartEvents)
	}
	home := s.Teams[0].Sets[1]
	if home.ServeRallies != 2 || home.Breakpoints != 1 || home.ReceiveRallies != 1 || home.Sideouts != 1 {
		t.Fatalf("home rally statistics: %+v", home)
	}
	away := s.Teams[1].Sets[1]
	if away.ReceiveRallies != 2 || away.Sideouts != 1 || away.ReceptionRallies != 1 || away.ReceptionWins != 1 {
		t.Fatalf("away rally statistics: %+v", away)
	}
	if s.Teams[1].Rotations[6].PointsAgainst != 2 || s.Teams[1].Rotations[5].PointsAgainst != 0 {
		t.Fatal("rotation must come from the serve, including an ace without reception")
	}
	if s.Teams[0].Phases[1].Total != 1 || s.Teams[0].Phases[2].Winners != 1 || s.Teams[1].Phases[0].Winners != 1 {
		t.Fatalf("attack phases: home=%+v away=%+v", s.Teams[0].Phases, s.Teams[1].Phases)
	}
}

func TestAnalyzeScoreCorrection(t *testing.T) {
	t.Parallel()
	f := dvw.NewFile()
	f.Section(dvw.SectionTeams).Lines = []dvw.Line{{Text: "1;Home;"}, {Text: "2;Away;"}}
	rows := []dvw.ScoutRecord{
		{Code: "*01SQ#", SetNumber: "1"},
		{Code: "*p05:00", SetNumber: "1"},
		{Code: "a02SQ=", SetNumber: "1"},
		{Code: "*p06:00", SetNumber: "1"},
	}
	if err := f.Section(dvw.SectionScout).SetScoutRecords(rows); err != nil {
		t.Fatal(err)
	}
	s, err := Analyze(f)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Warnings) == 0 || s.Teams[0].Sets[1].PointsFor != 1 || s.Teams[1].Sets[1].ServeRallies != 1 {
		t.Fatal("score jumps must not invent rally outcomes or leak pending contacts")
	}
}

func TestRotationPeriodsRallyBoundaries(t *testing.T) {
	t.Parallel()
	r := func(code, set, position string) dvw.ScoutRecord {
		return dvw.ScoutRecord{Code: code, SetNumber: set, HomeSetterPosition: position, VisitingSetterPosition: position}
	}
	for _, tc := range []struct {
		name string
		rows []dvw.ScoutRecord
		want []RotationPeriod
	}{
		{
			name: "score correction",
			rows: []dvw.ScoutRecord{r("*01SQ#", "1", "1"), r("*p05:00", "1", "1"), r("a02SQ=", "1", "2"), r("*p06:00", "1", "2")},
			want: []RotationPeriod{{Set: 1, Position: 2, Stats: TeamPeriod{PointsFor: 1, ReceiveRallies: 1, Sideouts: 1}}},
		},
		{
			name: "missing point records",
			rows: []dvw.ScoutRecord{r("*01SQ#", "1", "1")},
		},
		{
			name: "repeated serve",
			rows: []dvw.ScoutRecord{r("*01SQ+", "1", "1"), r("a02SQ=", "1", "2"), r("*p01:00", "1", "2")},
			want: []RotationPeriod{{Set: 1, Position: 2, Stats: TeamPeriod{PointsFor: 1, ReceiveRallies: 1, Sideouts: 1}}},
		},
		{
			name: "unknown rotations",
			rows: []dvw.ScoutRecord{r("*01SQ#", "1", ""), r("*p01:00", "1", "")},
			want: []RotationPeriod{{Set: 1, Stats: TeamPeriod{PointsFor: 1, ServeRallies: 1, Breakpoints: 1}}},
		},
		{
			name: "set boundary",
			rows: []dvw.ScoutRecord{r("a02SQ+", "1", "1"), r("*01SQ#", "2", "2"), r("*p01:00", "2", "2")},
			want: []RotationPeriod{{Set: 2, Position: 2, Stats: TeamPeriod{PointsFor: 1, ServeRallies: 1, Breakpoints: 1}}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := analysisFixture(t)
			if err := f.Section(dvw.SectionScout).SetScoutRecords(tc.rows); err != nil {
				t.Fatal(err)
			}
			s, err := Analyze(f)
			if err != nil {
				t.Fatal(err)
			}
			counts := func(p TeamPeriod) [6]int {
				return [6]int{p.PointsFor, p.PointsAgainst, p.ServeRallies, p.Breakpoints, p.ReceiveRallies, p.Sideouts}
			}
			if len(s.RotationPeriods) != 2*len(tc.want) {
				t.Fatalf("rotation periods: %+v", s.RotationPeriods)
			}
			for i, want := range tc.want {
				got := s.RotationPeriods[i]
				if got.Team != 0 || got.Set != want.Set || got.Position != want.Position || counts(got.Stats) != counts(want.Stats) {
					t.Fatalf("rotation period: %+v, want %+v", got, want)
				}
			}
			for _, p := range s.RotationPeriods {
				if counts(p.Stats) != counts(*s.Teams[p.Team].Sets[p.Set]) || counts(p.Stats) != counts(s.Teams[p.Team].Rotations[p.Position]) {
					t.Fatalf("rotation period differs from existing statistics: %+v", p)
				}
			}
			if tc.name == "repeated serve" && (s.Teams[0].Players[0].Rallies.ServeRallies != 0 || s.Teams[1].Players[0].Rallies.ServeRallies != 1) {
				t.Fatal("rally attributed to an earlier serve")
			}
		})
	}
}

func TestAnalyzeTimeouts(t *testing.T) {
	t.Parallel()
	f := dvw.NewFile()
	f.Section(dvw.SectionTeams).Lines = []dvw.Line{{Text: "1;Home;"}, {Text: "2;Away;"}}
	rows := []dvw.ScoutRecord{
		{Code: "*T", SetNumber: "1"},
		{Code: "*01SQ#", SetNumber: "1"},
		{Code: "*p01:00", SetNumber: "1"},
		{Code: "aT", SetNumber: "1"},
		{Code: "*T", SetNumber: "1"},
		{Code: "aT", SetNumber: "2"},
	}
	if err := f.Section(dvw.SectionScout).SetScoutRecords(rows); err != nil {
		t.Fatal(err)
	}
	s, err := Analyze(f)
	if err != nil {
		t.Fatal(err)
	}
	want := []Timeout{
		{Set: 1, Team: 0},
		{Set: 1, Team: 1, AfterPoint: 1, Home: 1},
		{Set: 1, Team: 0, AfterPoint: 1, Home: 1},
		{Set: 2, Team: 1},
	}
	if len(s.Timeouts) != len(want) {
		t.Fatalf("timeouts: %+v", s.Timeouts)
	}
	for i, timeout := range s.Timeouts {
		if timeout != want[i] {
			t.Errorf("timeout %d = %+v; want %+v", i, timeout, want[i])
		}
	}
	if len(s.Scores) != 1 || s.Teams[0].Total.Serve.Total != 1 || s.Teams[0].Sets[1].ServeRallies != 1 {
		t.Fatal("timeouts must not change contact, score, or rally totals")
	}
}

func TestChartErrors(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, code string
		want       int
	}{
		{"serve error", "*01SQ=", 1},
		{"attack error", "*01AH=", 1},
		{"set error", "*01EH=", 1},
		{"freeball error", "*01FH=", 1},
		{"block invasion", "*01BH/", 1},
		{"reception error excluded", "*01RH=", 0},
		{"blocked attack excluded", "*01AH/", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := dvw.NewFile()
			f.Section(dvw.SectionTeams).Lines = []dvw.Line{{Text: "1;Home;"}, {Text: "2;Away;"}}
			if err := f.Section(dvw.SectionScout).SetScoutRecords([]dvw.ScoutRecord{
				{Code: tc.code, SetNumber: "1"}, {Code: "ap00:01", SetNumber: "1"},
			}); err != nil {
				t.Fatal(err)
			}
			s, err := Analyze(f)
			if err != nil {
				t.Fatal(err)
			}
			p := s.Teams[0].Sets[1]
			if p.ChartErrors != tc.want || p.ErrorOpportunities != 1 {
				t.Fatalf("errors %d, opportunities %d", p.ChartErrors, p.ErrorOpportunities)
			}
		})
	}
}

func TestGodvwScoutSemantics(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name           string
		raw            string
		wantSkill      string
		wantTeam       string
		wantAce        bool
		wantBlock      bool
		wantError      bool
		wantPositive   bool
		wantTransition bool
	}{
		{name: "ace", raw: "*01SQ#", wantSkill: dvw.ScoutSkillServe, wantTeam: dvw.ScoutTeamHome, wantAce: true},
		{name: "block kill", raw: "a02BH#", wantSkill: dvw.ScoutSkillBlock, wantTeam: dvw.ScoutTeamVisiting, wantBlock: true},
		{name: "chart error", raw: "*01SQ=", wantSkill: dvw.ScoutSkillServe, wantTeam: dvw.ScoutTeamHome, wantError: true},
		{name: "positive reception", raw: "a02RH+", wantSkill: dvw.ScoutSkillReception, wantTeam: dvw.ScoutTeamVisiting, wantPositive: true},
		{name: "transition reception", raw: "a02RH-", wantSkill: dvw.ScoutSkillReception, wantTeam: dvw.ScoutTeamVisiting, wantTransition: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			code, err := dvw.ParseScoutCode(tc.raw)
			if err != nil {
				t.Fatal(err)
			}
			if !code.HasKnownSkill() || !code.HasKnownEvaluation() || !code.IsSkill(tc.wantSkill) || !code.IsTeam(tc.wantTeam) {
				t.Fatalf("decoded scout code has unexpected semantics: %+v", code)
			}
			if code.IsAce() != tc.wantAce || code.IsWinningBlock() != tc.wantBlock ||
				code.IsChartError() != tc.wantError || code.IsPositiveReception() != tc.wantPositive ||
				code.IsTransitionReception() != tc.wantTransition {
				t.Fatalf("semantic predicates do not match expected result: %+v", code)
			}
		})
	}

	code, err := dvw.ParseScoutCode("*C01.02")
	if err != nil {
		t.Fatal(err)
	}
	outgoing, incoming, ok := code.SubstitutionPlayers()
	if !code.Substitution || !ok || outgoing != 1 || incoming != 2 {
		t.Fatalf("substitution fields = %d, %d, %t; want 1, 2, true", outgoing, incoming, ok)
	}
}

func TestAddPeriodAllSkills(t *testing.T) {
	t.Parallel()
	p := Player{}
	for _, code := range []string{"*01SQ-", "*01RH!", "*01AH/", "*01BH+", "*01DH#", "*01EH=", "*01FH+"} {
		contact, err := dvw.ParseScoutCode(code)
		if err != nil {
			t.Fatal(err)
		}
		countContact(&p, contact)
	}
	var total TeamPeriod
	addPeriod(&total, TeamPeriod{Player: p})
	addPeriod(&total, TeamPeriod{Player: p})
	for i, skill := range allSkills(total.Player) {
		want := allSkills(p)[i].stats
		if skill.stats.Total != 2 {
			t.Errorf("%s total = %d, want 2", skill.name, skill.stats.Total)
		}
		for grade, n := range want.Evaluations {
			if got := skill.stats.Evaluations[grade]; got != 2*n {
				t.Errorf("%s grade %d = %d, want %d", skill.name, grade, got, 2*n)
			}
		}
	}
}

func TestAnalyzeEstimatedSetDuration(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, recorded, want string
		times                []string
		estimated            bool
	}{
		{name: "elapsed", times: []string{"20.00.00", "20.10.00", "20.20.30"}, want: "20.5", estimated: true},
		{name: "recorded duration preferred", recorded: "23", times: []string{"20.00.00", "20.20.30"}, want: "23"},
		{name: "midnight", times: []string{"23.55.00", "00.15.30"}, want: "20.5", estimated: true},
		{name: "missing timestamps", times: []string{"", ""}},
		{name: "one timestamp", times: []string{"20.00.00", ""}},
		{name: "identical timestamps", times: []string{"20.00.00", "20.00.00"}},
		{name: "out of order contacts", times: []string{"20.10.00", "20.05.00", "20.20.00"}, want: "15.0", estimated: true},
		{name: "out of order across midnight", times: []string{"00.01.00", "23.59.00", "00.02.00"}, want: "3.0", estimated: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := dvw.NewFile()
			f.Section(dvw.SectionTeams).Lines = []dvw.Line{{Text: "1;Home;"}, {Text: "2;Away;"}}
			f.Section(dvw.SectionSet).Lines = []dvw.Line{{Text: "True;;;;1-0;" + tc.recorded + ";"}}
			var records []dvw.ScoutRecord
			for i, stamp := range tc.times {
				code := "*01AH+"
				if i == 0 {
					code = "*01SQ+"
				} else if i == len(tc.times)-1 {
					code = "*p01:00"
				}
				records = append(records, dvw.ScoutRecord{Code: code, SetNumber: "1", Time: stamp})
			}
			// Setup/lineup timestamps must not extend the rally interval.
			records = append(records, dvw.ScoutRecord{Code: "**1set", SetNumber: "1", Time: "22.00.00"})
			// Another set must not extend this set's duration.
			records = append(records, dvw.ScoutRecord{Code: "*01SQ+", SetNumber: "2", Time: "22.30.00"})
			if err := f.Section(dvw.SectionScout).SetScoutRecords(records); err != nil {
				t.Fatal(err)
			}
			summary, err := Analyze(f)
			if err != nil {
				t.Fatal(err)
			}
			set := summary.Sets[0]
			if set.Duration != tc.want || set.DurationEstimated != tc.estimated {
				t.Fatalf("duration = %q (estimated %t), want %q (estimated %t)", set.Duration, set.DurationEstimated, tc.want, tc.estimated)
			}
			if summary.Sets[1].Duration != "" {
				t.Fatal("duration leaked into another set")
			}
		})
	}
}

func TestEstimatedDurationWithRealScoutingTimestamps(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile("testdata/mlafin_braslovce_nkbm.dvw")
	if err != nil {
		t.Fatal(err)
	}
	data, err = decodeInput(data, EncodingWindows1250)
	if err != nil {
		t.Fatal(err)
	}
	file, err := dvw.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	// Force timestamp inference; this fixture contains out-of-order contacts.
	file.Section(dvw.SectionSet).Lines = nil
	summary, err := Analyze(file)
	if err != nil {
		t.Fatal(err)
	}
	if len(summary.Sets) != 3 {
		t.Fatalf("got %d sets, want 3", len(summary.Sets))
	}
	for _, set := range summary.Sets {
		if set.Duration == "" || !set.DurationEstimated {
			t.Errorf("missing estimated duration for set %d", set.Number)
		}
	}
}

func TestAnalyzeVideoSetDuration(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, first, last, lastFile, recorded, want string
	}{
		{name: "video only", first: "166", last: "1783", lastFile: "1", want: "26.9"},
		{name: "decimal seconds", first: "0.5", last: "90.5", lastFile: "1", want: "1.5"},
		{name: "different video files", first: "166", last: "1783", lastFile: "2"},
		{name: "identical video timestamps", first: "10", last: "10", lastFile: "1"},
		{name: "missing video timestamp", first: "10", lastFile: "1"},
		{name: "invalid video timestamp", first: "NaN", last: "Infinity", lastFile: "1"},
		{name: "recorded duration preferred", first: "166", last: "1783", lastFile: "1", recorded: "28", want: "28"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := dvw.NewFile()
			f.Section(dvw.SectionTeams).Lines = []dvw.Line{{Text: "1;Home;"}, {Text: "2;Away;"}}
			f.Section(dvw.SectionSet).Lines = []dvw.Line{{Text: "True;;;;1-0;" + tc.recorded + ";"}}
			records := []dvw.ScoutRecord{
				{Code: "*01SQ+", SetNumber: "1", VideoFileNumber: "1", VideoTime: tc.first},
				{Code: "*p01:00", SetNumber: "1", VideoFileNumber: tc.lastFile, VideoTime: tc.last},
			}
			if err := f.Section(dvw.SectionScout).SetScoutRecords(records); err != nil {
				t.Fatal(err)
			}
			summary, err := Analyze(f)
			if err != nil {
				t.Fatal(err)
			}
			set := summary.Sets[0]
			if set.Duration != tc.want || set.DurationEstimated != (tc.want != "" && tc.recorded == "") {
				t.Fatalf("unexpected duration: %+v, want %q", set, tc.want)
			}
		})
	}
}

func TestRallyWinner(t *testing.T) {
	t.Parallel()
	before := Score{Home: 8, Away: 7}
	for _, tc := range []struct {
		name     string
		after    Score
		team     int
		complete bool
	}{
		{"home point", Score{Home: 9, Away: 7}, 0, true},
		{"away point", Score{Home: 8, Away: 8}, 1, true},
		{"unchanged", before, 0, false},
		{"jump", Score{Home: 10, Away: 7}, 0, false},
		{"correction", Score{Home: 7, Away: 7}, 0, false},
		{"mixed correction", Score{Home: 10, Away: 6}, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			team, complete := rallyWinner(before, tc.after)
			if team != tc.team || complete != tc.complete {
				t.Fatalf("got (%d,%t), want (%d,%t)", team, complete, tc.team, tc.complete)
			}
		})
	}
}
