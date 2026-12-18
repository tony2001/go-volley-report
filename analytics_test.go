package volleyreport

import (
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
