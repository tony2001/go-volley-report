package volleyreport

import (
	"bytes"
	"os/exec"
	"strings"
	"testing"

	dvw "github.com/tony2001/godvw"
)

func TestPlayerReviewRallies(t *testing.T) {
	t.Parallel()
	file := analysisFixture(t)
	file.Section(dvw.SectionVideo).Lines = []dvw.Line{{Text: "Camera0=/videos/match/C0028.MP4"}, {Text: `Camera1=C:\videos\C0029.MP4`}}
	records := []dvw.ScoutRecord{
		{Code: "*01SQ=", SetNumber: "1", VideoFileNumber: "1", VideoTime: "0"},
		{Code: "ap00:01", SetNumber: "1"},
		{Code: "a02SQ+", SetNumber: "1"},
		{Code: "*01RH=", SetNumber: "1", VideoFileNumber: "1", VideoTime: "61.250"},
		{Code: "ap00:02", SetNumber: "1"},
		{Code: "*01SQ+", SetNumber: "1"},
		{Code: "a02AH/", SetNumber: "1", VideoFileNumber: "2", VideoTime: "5.1"},
		{Code: "*p01:02", SetNumber: "1"},
		{Code: "*01SQ=", SetNumber: "1"}, // A new serve without a closing point leaves this unknown.
		{Code: "*01SQ+", SetNumber: "1"},
		{Code: "a02EH=", SetNumber: "1"},
		{Code: "ap01:05", SetNumber: "1"}, // Score jump must not supply a rally ID.
		{Code: "a02DH=", SetNumber: "1", VideoTime: "NaN"},
		{Code: "*p02:05", SetNumber: "1"},
		{Code: "a02FH=", SetNumber: "2"},
		{Code: "a02BH/", SetNumber: "2"},
	}
	if err := file.Section(dvw.SectionScout).SetScoutRecords(records); err != nil {
		t.Fatal(err)
	}
	summary, err := Analyze(file)
	if err != nil {
		t.Fatal(err)
	}
	if len(summary.ReviewActions) != 8 {
		t.Fatalf("got %d review actions: %+v", len(summary.ReviewActions), summary.ReviewActions)
	}
	want := []string{"Service error", "Reception error", "Blocked", "Service error", "Set error", "Dig error", "Freeball error", "Invasion"}
	for i, action := range summary.ReviewActions {
		if action.Outcome != want[i] {
			t.Fatalf("action %d: %+v", i, action)
		}
		known := i == 0 || i == 1 || i == 2 || i == 5
		if action.ScoreKnown != known {
			t.Fatalf("action %d score association: %+v", i, action)
		}
	}
	if summary.ReviewActions[2].Team != 1 || summary.ReviewActions[2].Player != 2 || summary.ReviewActions[2].Home != 1 || summary.ReviewActions[2].Away != 2 {
		t.Fatal("wrong player/team/score for blocked attack")
	}
	if reviewTime(summary.ReviewActions[0].VideoTime) != "00:00:00" || reviewTime(summary.ReviewActions[1].VideoTime) != "00:01:01" {
		t.Fatal("source action timing lost")
	}
	if summary.ReviewActions[0].Video != "C0028.MP4" || summary.ReviewActions[2].Video != "C0029.MP4" {
		t.Fatal("video references did not resolve to filenames")
	}
	if summary.ReviewActions[5].VideoTime != "" {
		t.Fatal("nonfinite timestamp retained")
	}
	filtered, err := AnalyzeSets(file, []int{2})
	if err != nil {
		t.Fatal(err)
	}
	if len(filtered.ReviewActions) != 2 {
		t.Fatal("review list ignores set filter")
	}
	tool, err := exec.LookPath("pdftotext")
	if err != nil {
		t.Skip("pdftotext unavailable")
	}
	var pdf bytes.Buffer
	if err := WritePDFWithReport(&pdf, summary, ReportPlayers); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(tool, "-layout", "-", "-")
	cmd.Stdin = &pdf
	output, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	content := strings.Join(strings.Fields(string(output)), " ")
	if strings.Contains(content, "/videos/") || strings.Contains(content, `C:\videos`) || strings.Contains(content, "00:01:01.250") {
		t.Fatal("PDF exposes paths or fractional seconds")
	}
	for _, want := range []string{"Errors and blocked attacks", "3 (1-2)", "00:01:01", "00:00:05", "Unknown", "Invasion", "C0028.MP4", "C0029.MP4"} {
		if !strings.Contains(content, want) {
			t.Fatalf("PDF missing %q", want)
		}
	}
}

func TestReviewTime(t *testing.T) {
	t.Parallel()
	for raw, want := range map[string]string{"": "-", "NaN": "-", "+Inf": "-", "-1": "-", "invalid": "-", "3599.9996": "00:59:59"} {
		if got := reviewTime(raw); got != want {
			t.Fatalf("reviewTime(%q)=%q, want %q", raw, got, want)
		}
	}
}

func TestPlayerReviewPagination(t *testing.T) {
	t.Parallel()
	summary := &Summary{}
	summary.Teams[0] = Team{Name: "Home", Players: []Player{{Number: 1, Name: "Player"}}}
	for i := 0; i < 31; i++ {
		summary.ReviewActions = append(summary.ReviewActions, ReviewAction{Team: 0, Player: 1, Set: 1, Skill: "Serve", Outcome: "Service error", Home: i, ScoreKnown: true})
	}
	var pdf bytes.Buffer
	if err := WritePDFWithReport(&pdf, summary, ReportPlayers); err != nil {
		t.Fatal(err)
	}
	if got := pdfPageCount(pdf.Bytes()); got != 4 {
		t.Fatalf("got %d pages, want comparison, profile and two review pages", got)
	}
}

func TestReviewVideoFiles(t *testing.T) {
	t.Parallel()
	file := dvw.NewFile()
	file.Section(dvw.SectionVideo).Lines = []dvw.Line{
		{Text: "Camera0=/matches/set=1.mp4"},
		{Text: `Camera2=C:\matches\set3.mp4`},
		{Text: "Camera1="},
		{Text: "Camera-1=/invalid.mp4"},
		{Text: "CameraX=/invalid.mp4"},
	}
	files := reviewVideoFiles(file)
	if len(files) != 2 || files[1] != "set=1.mp4" || files[3] != "set3.mp4" || files[2] != "" {
		t.Fatalf("incorrect filename mapping: %v", files)
	}
}
