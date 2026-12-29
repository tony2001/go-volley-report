package volleyreport

import (
	"bytes"
	"strings"
	"testing"

	dvw "github.com/tony2001/godvw"
)

func TestAnalyze(t *testing.T) {
	t.Parallel()
	f := dvw.NewFile()
	f.Section(dvw.SectionTeams).Lines = []dvw.Line{{Text: "1;Home;"}, {Text: "2;Away;"}}
	records := make([]dvw.ScoutRecord, 0, 15)
	for _, code := range []string{"*01SQ#", "*01AH#", "*01AH=", "*01AH/", "*01AH+", "*01RH#", "*01RH+", "*01RH=", "*01BH#", "*01DH+", "*01EH=", "*01FH+", "a02SQ=", "*$$SQ#", "*p01:00"} {
		records = append(records, dvw.ScoutRecord{Code: code, SetNumber: "1"})
	}
	if err := f.Section(dvw.SectionScout).SetScoutRecords(records); err != nil {
		t.Fatal(err)
	}
	summary, err := Analyze(f)
	if err != nil {
		t.Fatal(err)
	}
	p := summary.Teams[0].Players[0]
	if p.Attack.Total != 4 || p.Attack.Winners != 1 || p.Attack.Errors != 1 || p.Attack.Blocked != 1 {
		t.Fatalf("attack statistics: %+v", p.Attack)
	}
	if got := percent(p.Attack.Winners-p.Attack.Errors-p.Attack.Blocked, p.Attack.Total); got != "-25%" {
		t.Fatalf("attack efficiency = %s", got)
	}
	if got := playerValues(p)[14]; got != "-25%" {
		t.Fatalf("player page attack efficiency = %s", got)
	}
	if p.Reception.Positive != 2 || p.Reception.Perfect != 1 || p.Reception.Errors != 1 {
		t.Fatalf("reception: %+v", p.Reception)
	}
	if p.Dig.Total != 1 || p.Dig.Positive != 1 || p.Set.Errors != 1 || p.Freeball.Positive != 1 {
		t.Fatalf("other skills: dig=%+v set=%+v freeball=%+v", p.Dig, p.Set, p.Freeball)
	}
	if p.Sets[1] == nil || p.Sets[1].Dig.Total != 1 || p.Sets[1].Attack.Total != p.Attack.Total {
		t.Fatalf("set split: %+v", p.Sets[1])
	}
	// The final serve is by an unknown player, so earlier contacts cannot
	// attribute this rally to player 1.
	if p.Rallies != (RallyStats{}) || p.Sets[1].Rallies != (RallyStats{}) || p.Rotations[0] != (RallyStats{}) {
		t.Fatalf("player rally attribution: %+v", p.Rallies)
	}
	if summary.Teams[0].Total.Serve.Winners != 2 || p.Serve.Winners != 1 {
		t.Fatal("unknown-player contact lost or assigned to player")
	}
	if len(summary.Scores) != 1 || summary.Scores[0] != (Score{1, 1, 0}) {
		t.Fatalf("scores: %+v", summary.Scores)
	}
	if percent(0, 0) != "-" {
		t.Fatal("missing attempts must not be shown as zero percent")
	}
	var pdf bytes.Buffer
	if err := WritePDF(&pdf, summary); err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(pdf.Bytes(), []byte("%PDF-")) {
		t.Fatal("invalid PDF output")
	}
	if got := pdfPageCount(pdf.Bytes()); got != 4 {
		t.Fatalf("default report has %d pages, want 4 (summary, comparison, and two team breakdowns)", got)
	}

	var extendedPDF bytes.Buffer
	if err := WritePDFWithReport(&extendedPDF, summary, ReportExtended); err != nil {
		t.Fatal(err)
	}
	// Both fixture players have review actions and receive a review page.
	wantPages := 9 + 2*(len(summary.Teams[0].Players)+len(summary.Teams[1].Players))
	if got := pdfPageCount(extendedPDF.Bytes()); got != wantPages {
		t.Fatalf("extended report has %d pages, want %d", got, wantPages)
	}
}

func TestWritePDFWithReportNilWriter(t *testing.T) {
	t.Parallel()
	if err := WritePDFWithReport(nil, &Summary{}, ReportDefault); err == nil {
		t.Fatal("expected an error for a nil PDF writer")
	}
}

func pdfPageCount(data []byte) int {
	return bytes.Count(data, []byte("/Type /Page")) - bytes.Count(data, []byte("/Type /Pages"))
}

func TestBlockEfficiency(t *testing.T) {
	t.Parallel()
	var player Player
	for _, raw := range []string{"*01BH#", "*01BH#", "*01BH=", "*01BH/", "*01BH+"} {
		code, err := dvw.ParseScoutCode(raw)
		if err != nil {
			t.Fatal(err)
		}
		countContact(&player, code)
	}
	if got := player.Block; got.Total != 5 || got.Winners != 2 || got.Errors != 2 || got.Efficiency != 0 {
		t.Fatalf("block statistics = %+v", got)
	}
}

func TestContactWithoutSet(t *testing.T) {
	t.Parallel()
	f := dvw.NewFile()
	f.Section(dvw.SectionTeams).Lines = []dvw.Line{{Text: "1;Home;"}, {Text: "2;Away;"}}
	if err := f.Section(dvw.SectionScout).SetScoutRecords([]dvw.ScoutRecord{{Code: "*01SQ#"}}); err != nil {
		t.Fatal(err)
	}
	summary, err := Analyze(f)
	if err != nil {
		t.Fatal(err)
	}
	if summary.Teams[0].Players[0].Serve.Total != 1 || len(summary.Teams[0].Players[0].Sets) != 0 {
		t.Fatal("contact without set should count only in match totals")
	}
	if !strings.Contains(strings.Join(summary.Warnings, "\n"), "included in match totals only") {
		t.Fatalf("missing set diagnostic: %v", summary.Warnings)
	}
}

func TestRallyUnknownFirstContact(t *testing.T) {
	t.Parallel()
	summary := &Summary{}
	summary.Teams[0].Players = []Player{{Number: 1}}
	summary.Teams[0].Sets = map[int]*TeamPeriod{}
	summary.Teams[1].Sets = map[int]*TeamPeriod{}
	contacts := make([]rallyContact, 0, 2)
	for _, raw := range []string{"*$$SQ#", "*01SQ#"} {
		code, err := dvw.ParseScoutCode(raw)
		if err != nil {
			t.Fatal(err)
		}
		contacts = append(contacts, rallyContact{code: code})
	}
	period := func(team, set int) *TeamPeriod {
		if summary.Teams[team].Sets[set] == nil {
			summary.Teams[team].Sets[set] = &TeamPeriod{}
		}
		return summary.Teams[team].Sets[set]
	}
	addRallyResults(summary, contacts, 1, 0, 0, [2]int{}, period)
	if got := summary.Teams[0].Players[0].Rallies; got.ServeRallies != 0 || got.Breakpoints != 0 {
		t.Fatalf("rally assigned to later serve: %+v", got)
	}
}

func TestSetChartWidthRatios(t *testing.T) {
	t.Parallel()

	summary := &Summary{
		Sets: []SetInfo{{Number: 1}, {Number: 2}, {Number: 3}, {Number: 4}, {Number: 5}},
		Scores: []Score{
			{Set: 1},
			{Set: 1},
			{Set: 1},
			{Set: 1},
			{Set: 2},
			{Set: 2},
			{Set: 2},
			{Set: 3},
			{Set: 3},
			{Set: 3},
			{Set: 3},
			{Set: 4},
			{Set: 4},
			{Set: 4},
			{Set: 4},
			{Set: 5},
			{Set: 5},
		},
	}

	got := setChartWidthRatios(summary)
	for set := 1; set <= 4; set++ {
		if got[set] != 1 {
			t.Errorf("set %d width ratio = %v, want 1", set, got[set])
		}
	}
	if got[5] != 0.5 {
		t.Errorf("set 5 width ratio = %v, want 0.5", got[5])
	}
}

func TestAnalyzeUnsupportedSkillAndEvaluation(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, code string }{
		{"unknown evaluation", "*01AH?"},
		{"unknown skill", "*01ZH#"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := dvw.NewFile()
			f.Section(dvw.SectionTeams).Lines = []dvw.Line{{Text: "1;Home;"}, {Text: "2;Away;"}}
			if err := f.Section(dvw.SectionScout).SetScoutRecords([]dvw.ScoutRecord{{Code: tc.code}}); err != nil {
				t.Fatal(err)
			}
			summary, err := Analyze(f)
			if err != nil {
				t.Fatalf("Analyze() error = %v", err)
			}
			if len(summary.Warnings) == 0 || !strings.Contains(summary.Warnings[0], "Row 1") {
				t.Fatalf("expected row warning, got %v", summary.Warnings)
			}
			if err := WritePDF(&bytes.Buffer{}, summary); err != nil {
				t.Fatalf("WritePDF() error = %v", err)
			}
			if tc.name == "unknown evaluation" && summary.Teams[0].Players[0].Attack.Total != 1 {
				t.Fatal("unknown evaluation should still count as a neutral attack contact")
			}
			if tc.name == "unknown skill" && len(summary.Teams[0].Players) != 0 {
				t.Fatal("unknown skill should not be assigned to a recognized skill statistic")
			}
		})
	}
}

func TestAnalyzeAllActionGrades(t *testing.T) {
	t.Parallel()
	for skillIndex, skill := range []string{"S", "R", "A", "B", "D", "E", "F"} {
		t.Run(skill, func(t *testing.T) {
			t.Parallel()
			f := dvw.NewFile()
			f.Section(dvw.SectionTeams).Lines = []dvw.Line{{Text: "1;Home;"}, {Text: "2;Away;"}}
			var records []dvw.ScoutRecord
			for _, grade := range "=/-!+#?" {
				records = append(records, dvw.ScoutRecord{Code: "*01" + skill + "H" + string(grade), SetNumber: "1", HomeSetterPosition: "2"})
			}
			// Unknown players must appear in team totals without being attributed to player 1.
			records = append(records, dvw.ScoutRecord{Code: "*$$" + skill + "H-", SetNumber: "1", HomeSetterPosition: "2"})
			if err := f.Section(dvw.SectionScout).SetScoutRecords(records); err != nil {
				t.Fatal(err)
			}
			summary, err := Analyze(f)
			if err != nil {
				t.Fatal(err)
			}
			team := summary.Teams[0]
			for i, stats := range allSkills(team.Total) {
				if i != skillIndex {
					continue
				}
				want := [7]int{1, 1, 2, 1, 1, 1, 1}
				if stats.stats.Total != 8 || stats.stats.Evaluations != want {
					t.Fatalf("team %s: %+v", stats.name, stats.stats)
				}
				for label, player := range map[string]Player{"set": team.Sets[1].Player, "rotation": team.Rotations[2].Player} {
					if got := allSkills(player)[i].stats.Evaluations; got != want {
						t.Errorf("%s grades = %v, want %v", label, got, want)
					}
				}
				p := team.Players[0]
				if skillIndex >= 4 {
					stats := allSkills(p)[i].stats
					if stats.Positive != 2 || stats.Perfect != 1 {
						t.Errorf("positive/perfect %s counts: %+v", skill, stats)
					}
				}
				if got := allSkills(p)[i].stats.Evaluations; got != [7]int{1, 1, 1, 1, 1, 1, 1} {
					t.Errorf("player grades = %v", got)
				}
				period := playerPeriod(p, 1)
				if got := allSkills(Player{Serve: period.Serve, Reception: period.Reception, Attack: period.Attack, Block: period.Block, Dig: period.Dig, Set: period.Set, Freeball: period.Freeball})[i].stats.Evaluations; got != [7]int{1, 1, 1, 1, 1, 1, 1} {
					t.Errorf("player set grades = %v", got)
				}
			}
		})
	}
}
