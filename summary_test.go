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
	records := []dvw.ScoutRecord{}
	for _, code := range []string{"*01SQ#", "*01AH#", "*01AH=", "*01AH/", "*01AH+", "*01RH#", "*01RH+", "*01RH=", "*01BH#", "a02SQ=", "*$$SQ#", "*p01:00"} {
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
	if p.Reception.Positive != 2 || p.Reception.Perfect != 1 || p.Reception.Errors != 1 {
		t.Fatalf("reception: %+v", p.Reception)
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
}

func TestAnalyzeUnsupportedSkillAndEvaluation(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, code string }{
		{"unknown evaluation", "*01AH?"},
		{"unknown skill", "*01ZH#"},
	} {
		t.Run(tc.name, func(t *testing.T) {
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
