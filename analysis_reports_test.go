package volleyreport

import (
	"bytes"
	"image/color"
	"image/png"
	"math"
	"os/exec"
	"slices"
	"strings"
	"testing"

	dvw "github.com/tony2001/godvw"
)

func analysisFixture(t *testing.T) *dvw.File {
	t.Helper()
	f := dvw.NewFile()
	f.Section(dvw.SectionTeams).Lines = []dvw.Line{{Text: "1;Home;0;;;"}, {Text: "2;Away;0;;;"}}
	rows := []dvw.ScoutRecord{
		{Code: "*01SQ+", SetNumber: "1", HomeSetterPosition: "1", VisitingSetterPosition: "6", StartCoordinate: "0588", EndCoordinate: "7030"},
		{Code: "a02RH+", SetNumber: "1", VisitingSetterPosition: "6"},
		{Code: "a03EH+", SetNumber: "1", VisitingSetterPosition: "6"},
		{Code: "a04AH#PP~31", SetNumber: "1", VisitingSetterPosition: "6", StartCoordinate: "1020", EndCoordinate: "9080"},
		{Code: "ap00:01", SetNumber: "1"},
		// No set in this rally: do not inherit setter 3 from the previous rally.
		{Code: "a02SQ+", SetNumber: "1", HomeSetterPosition: "6", VisitingSetterPosition: "6"},
		{Code: "*01AH#", SetNumber: "1"},
		{Code: "*p01:01", SetNumber: "1"},
		{Code: "*01SQ#", SetNumber: "2"},
		{Code: "*p01:00", SetNumber: "2"},
	}
	if err := f.Section(dvw.SectionScout).SetScoutRecords(rows); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestAnalysisReports(t *testing.T) {
	t.Parallel()
	f := analysisFixture(t)
	s, err := Analyze(f)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Locations) != 5 {
		t.Fatalf("locations: %+v", s.Locations)
	}
	first := s.Locations[0]
	if first.Start == nil || first.Start.X != 87 || first.Start.Y != 5 || first.End == nil || first.End.X != 29 || first.End.Y != 70 {
		t.Fatalf("coordinates: %+v", first)
	}
	if s.Locations[2].Start != nil {
		t.Fatal("missing coordinates invented")
	}
	if len(s.Distribution) != 2 {
		t.Fatalf("distribution: %+v", s.Distribution)
	}
	if s.Distribution[0].Setter != 0 || s.Distribution[1].Setter != 3 || s.Distribution[1].Reception != "+" || s.Distribution[1].Kills != 1 {
		t.Fatalf("distribution: %+v", s.Distribution)
	}
	if s.Distribution[1].Combination != "PP" {
		t.Fatalf("combination: %+v", s.Distribution[1])
	}
	var away RotationPeriod
	for _, p := range s.RotationPeriods {
		if p.Team == 1 && p.Set == 1 && p.Position == 6 {
			away = p
		}
	}
	if away.Stats.Sideouts != 1 || away.Stats.ReceiveRallies != 1 || away.Stats.Breakpoints != 0 || away.Stats.ServeRallies != 1 {
		t.Fatalf("rotation: %+v", away)
	}
	for _, report := range []Report{ReportRotations, ReportPlayers, ReportCourt, ReportSetter} {
		var output bytes.Buffer
		if err := WritePDFWithReport(&output, s, report); err != nil {
			t.Fatalf("%s: %v", report, err)
		}
		if !bytes.HasPrefix(output.Bytes(), []byte("%PDF-")) {
			t.Fatalf("%s: no PDF", report)
		}
	}
}

func TestAnalyzeSetsDoesNotMutateSource(t *testing.T) {
	t.Parallel()
	f := analysisFixture(t)
	var before, after bytes.Buffer
	if err := f.Write(&before); err != nil {
		t.Fatal(err)
	}
	s, err := AnalyzeSets(f, []int{2})
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Sets) != 1 || s.Sets[0].Number != 2 || s.Teams[0].Total.Serve.Total != 1 || len(s.Distribution) != 0 {
		t.Fatalf("set filter leaked data: %+v", s)
	}
	if err := f.Write(&after); err != nil {
		t.Fatal(err)
	}
	if before.String() != after.String() {
		t.Fatal("source file changed")
	}
	if _, err := AnalyzeSets(f, []int{0}); err == nil {
		t.Fatal("invalid set accepted")
	}
}

func TestAnalyzeSetsScope(t *testing.T) {
	t.Parallel()
	sets := []int{2, 1, 2}
	s, err := AnalyzeSets(analysisFixture(t), sets)
	if err != nil {
		t.Fatal(err)
	}
	sets[0] = 5
	if !slices.Equal(s.SelectedSets, []int{1, 2}) {
		t.Fatalf("selected sets: %v", s.SelectedSets)
	}
	s, err = AnalyzeSets(analysisFixture(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.SelectedSets) != 0 || len(reportScopeRows(s)) != 0 {
		t.Fatal("unfiltered report has a set scope")
	}
}

func TestAnalyzeSetsFiltersParticipation(t *testing.T) {
	t.Parallel()
	f := analysisFixture(t)
	for _, name := range []string{dvw.SectionPlayersHome, dvw.SectionPlayersVisiting} {
		f.Section(name).Lines = []dvw.Line{
			{Text: "0;9;1;3;;;;;;Excluded;Starter;"},
			{Text: "0;10;2;*;;;;;;Excluded;Substitute;"},
			{Text: "0;11;3;*;;;;;;Excluded;Libero;;L"},
			{Text: "0;12;4;1;2;;;;;Selected;Starter;"},
		}
	}
	var before, after bytes.Buffer
	if err := f.Write(&before); err != nil {
		t.Fatal(err)
	}
	s, err := AnalyzeSets(f, []int{2})
	if err != nil {
		t.Fatal(err)
	}
	for team := range s.Teams {
		for _, number := range []int{9, 10, 11, 12} {
			p := findPlayer(s, team, number)
			if p == nil {
				t.Fatalf("team %d: missing roster player %d", team, number)
			}
			want := [6]string{}
			if number == 12 {
				want[1] = "2"
			}
			if p.Starting != want {
				t.Fatalf("team %d player %d: participation %v, want %v", team, number, p.Starting, want)
			}
		}
	}
	if err := f.Write(&after); err != nil {
		t.Fatal(err)
	}
	if before.String() != after.String() {
		t.Fatal("source roster changed")
	}
	tool, err := exec.LookPath("pdftotext")
	if err != nil {
		t.Skip("pdftotext is unavailable")
	}
	var output bytes.Buffer
	if err := WritePDFWithReport(&output, s, ReportDefault); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(tool, "-", "-")
	cmd.Stdin = &output
	content, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(content), "Excluded") || !strings.Contains(string(content), "Selected") {
		t.Fatalf("incorrect participants in filtered PDF: %s", content)
	}
}

func TestFilteredPDFScope(t *testing.T) {
	t.Parallel()
	tool, err := exec.LookPath("pdftotext")
	if err != nil {
		t.Skip("pdftotext is unavailable")
	}
	s, err := AnalyzeSets(analysisFixture(t), []int{2})
	if err != nil {
		t.Fatal(err)
	}
	s.Warnings = append(s.Warnings,
		"Row 1349: unknown player; included in team totals only",
		"Row 1350: unsupported evaluation; counted as a neutral contact",
	)
	for _, report := range []Report{ReportDefault, ReportExtended, ReportRotations, ReportPlayers, ReportCourt, ReportSetter} {
		t.Run(string(report), func(t *testing.T) {
			t.Parallel()
			var output bytes.Buffer
			if err := WritePDFWithReport(&output, s, report); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(tool, "-", "-")
			cmd.Stdin = &output
			content, err := cmd.Output()
			if err != nil {
				t.Fatal(err)
			}
			text := strings.Join(strings.Fields(string(content)), " ")
			if !strings.Contains(text, "Report scope: sets [2]. Match result metadata can include other sets.") {
				t.Fatalf("PDF is missing the set scope: %s", text)
			}
			for _, diagnostic := range append([]string{"Data notes", "Data diagnostics:"}, s.Warnings...) {
				if strings.Contains(text, diagnostic) {
					t.Fatalf("PDF includes input diagnostics: %s", text)
				}
			}
		})
	}
}

func TestParseCourtPoint(t *testing.T) {
	t.Parallel()
	for _, value := range []string{"", "~", "0000", "10001", "-101", "-1-1", "ab12"} {
		if parseCourtPoint(value) != nil {
			t.Fatalf("accepted %q", value)
		}
	}
	for _, tc := range []struct {
		value string
		want  CourtPoint
	}{
		{"0001", CourtPoint{X: 0, Y: 0}},
		{"0100", CourtPoint{X: 99, Y: 0}},
		{"0101", CourtPoint{X: 0, Y: 1}},
		{"0588", CourtPoint{X: 87, Y: 5}},
		{"9901", CourtPoint{X: 0, Y: 99}},
		{"10000", CourtPoint{X: 99, Y: 99}},
	} {
		got := parseCourtPoint(tc.value)
		if got == nil || *got != tc.want {
			t.Errorf("parseCourtPoint(%q) = %v, want %v", tc.value, got, tc.want)
		}
	}
}

func TestCourtChartOrientation(t *testing.T) {
	t.Parallel()
	lower := LocatedContact{Start: parseCourtPoint("1090"), End: parseCourtPoint("9011"), Evaluation: "#"}
	upper := LocatedContact{Start: parseCourtPoint("9011"), End: parseCourtPoint("1090"), Evaluation: "#"}
	lowerChart, err := courtChart([]LocatedContact{lower})
	if err != nil {
		t.Fatal(err)
	}
	upperChart, err := courtChart([]LocatedContact{upper})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(lowerChart, upperChart) {
		t.Fatal("opposite court directions did not normalize to the same image")
	}
	img, err := png.Decode(bytes.NewReader(lowerChart))
	if err != nil {
		t.Fatal(err)
	}
	green := color.RGBA{25, 140, 80, 255}
	if got := color.RGBAModel.Convert(img.At(270, 503)); got != green {
		t.Fatalf("start circle is not at the bottom right: %v", got)
	}
}

func TestCourtPixelGeometry(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		point CourtPoint
		x, y  int
	}{
		{"bottom left", CourtPoint{X: 9.5, Y: 9.5}, 52, 506},
		{"top right", CourtPoint{X: 89.5, Y: 90.5}, 268, 74},
		{"net center", CourtPoint{X: 49.5, Y: 50}, 160, 290},
		{"lower attack line", CourtPoint{X: 49.5, Y: 36.5}, 160, 362},
		{"upper attack line", CourtPoint{X: 49.5, Y: 63.5}, 160, 218},
		{"behind baseline", CourtPoint{X: 49.5, Y: 0}, 160, 557},
		{"left of sideline", CourtPoint{X: 0, Y: 50}, 26, 290},
		{"middle attack", CourtPoint{X: 49, Y: 44}, 159, 322},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			x, y := courtPixel(tc.point)
			if x != tc.x || y != tc.y {
				t.Fatalf("courtPixel(%+v) = (%d, %d), want (%d, %d)", tc.point, x, y, tc.x, tc.y)
			}
		})
	}
}

func TestDistributionDoesNotLinkAcrossOpponentContact(t *testing.T) {
	t.Parallel()
	f := analysisFixture(t)
	rows := []dvw.ScoutRecord{{Code: "*03EH+", SetNumber: "1"}, {Code: "a04BH+", SetNumber: "1"}, {Code: "*01AH#", SetNumber: "1"}}
	if err := f.Section(dvw.SectionScout).SetScoutRecords(rows); err != nil {
		t.Fatal(err)
	}
	s, err := Analyze(f)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Distribution) != 1 || s.Distribution[0].Setter != 0 {
		t.Fatal("set linked across an opponent touch")
	}
	var out bytes.Buffer
	if _, err := GeneratePDF(strings.NewReader("invalid"), &out, Options{Report: ReportCourt}); err == nil || out.Len() != 0 {
		t.Fatal("invalid input wrote output")
	}
}

func TestDistributionDoesNotLinkAcrossUnsupportedContact(t *testing.T) {
	t.Parallel()
	for _, contact := range []string{"a04ZH+", "*04ZH+"} {
		t.Run(contact, func(t *testing.T) {
			t.Parallel()
			f := analysisFixture(t)
			rows := []dvw.ScoutRecord{
				{Code: "*03EH+", SetNumber: "1"},
				{Code: contact, SetNumber: "1"},
				{Code: "*01AH#", SetNumber: "1"},
			}
			if err := f.Section(dvw.SectionScout).SetScoutRecords(rows); err != nil {
				t.Fatal(err)
			}
			s, err := Analyze(f)
			if err != nil {
				t.Fatal(err)
			}
			if len(s.Distribution) != 1 || s.Distribution[0].Setter != 0 {
				t.Fatalf("set linked across an unsupported contact: %+v", s.Distribution)
			}
		})
	}
}

func TestAnalysisMissingSetDoesNotResetRallyState(t *testing.T) {
	t.Parallel()
	f := analysisFixture(t)
	rows := []dvw.ScoutRecord{
		{Code: "*01SQ#", SetNumber: "1", HomeSetterPosition: "1"},
		{Code: "*p01:00", SetNumber: "1"},
		{Code: "*02DH+"},
		{Code: "*01SQ+", SetNumber: "1", HomeSetterPosition: "1"},
		{Code: "*03EH+", SetNumber: "1"},
		{Code: "a04DH+"},
		{Code: "*01AH#", SetNumber: "1"},
		{Code: "*p02:00", SetNumber: "1"},
	}
	if err := f.Section(dvw.SectionScout).SetScoutRecords(rows); err != nil {
		t.Fatal(err)
	}
	s, err := Analyze(f)
	if err != nil {
		t.Fatal(err)
	}
	var home RotationPeriod
	for _, p := range s.RotationPeriods {
		if p.Team == 0 && p.Set == 1 && p.Position == 1 {
			home = p
		}
	}
	if home.Stats.PointsFor != 2 || home.Stats.ServeRallies != 2 || home.Stats.Breakpoints != 2 {
		t.Fatalf("missing set reset rally state: %+v", home)
	}
	if home.Stats.ServeRallies != s.Teams[0].Sets[1].ServeRallies {
		t.Fatal("rotation and set rally counts differ")
	}
	if len(s.Distribution) != 1 || s.Distribution[0].Setter != 0 {
		t.Fatalf("set linked across a contact without a set number: %+v", s.Distribution)
	}
	if s.Teams[0].Total.Dig.Total != 1 || s.Teams[0].Sets[1].Dig.Total != 0 {
		t.Fatal("contact without a set number must count in match totals only")
	}
}

func TestSetterPDFShares(t *testing.T) {
	t.Parallel()
	tool, err := exec.LookPath("pdftotext")
	if err != nil {
		t.Skip("pdftotext is unavailable")
	}
	s := &Summary{Distribution: []Distribution{
		{Team: 0, Set: 1, Setter: 3, Rotation: 1, Reception: "+", Attacker: 1, Zone: "4", Combination: "X5", Attempts: 1},
		{Team: 0, Set: 1, Setter: 3, Rotation: 1, Reception: "+", Attacker: 2, Zone: "2", Combination: "V5", Attempts: 3},
		{Team: 1, Set: 1, Setter: 3, Rotation: 1, Reception: "+", Attacker: 4, Attempts: 2},
		{Team: 0, Set: 2, Setter: 3, Rotation: 1, Reception: "+", Attacker: 5, Attempts: 2},
		{Team: 0, Set: 1, Setter: 6, Rotation: 1, Reception: "+", Attacker: 7, Attempts: 2},
		{Team: 0, Set: 1, Setter: 3, Rotation: 2, Reception: "+", Attacker: 8, Attempts: 2},
		{Team: 0, Set: 1, Setter: 3, Rotation: 1, Reception: "#", Attacker: 9, Attempts: 2},
	}}
	var output bytes.Buffer
	if err := WritePDFWithReport(&output, s, ReportSetter); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(tool, "-layout", "-", "-")
	cmd.Stdin = &output
	content, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"1": "25%", "2": "75%", "4": "100%", "5": "100%", "7": "100%", "8": "100%", "9": "100%"}
	for line := range strings.SplitSeq(string(content), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 13 {
			continue
		}
		if share, ok := want[fields[4]]; ok {
			if fields[8] != share {
				t.Errorf("attacker %s: share %s, want %s", fields[4], fields[8], share)
			}
			delete(want, fields[4])
		}
	}
	if len(want) != 0 {
		t.Fatalf("missing attacker rows: %v\n%s", want, content)
	}
}

func TestPlayerDirectionPages(t *testing.T) {
	t.Parallel()
	tool, err := exec.LookPath("pdftotext")
	if err != nil {
		t.Skip("pdftotext is unavailable")
	}
	f := analysisFixture(t)
	rows := []dvw.ScoutRecord{
		{Code: "*07SQ+", SetNumber: "1", StartCoordinate: "1067", EndCoordinate: "7724"},
		{Code: "*07SQ+", SetNumber: "1", StartCoordinate: "1067"},
		{Code: "*07AH#", SetNumber: "1", StartCoordinate: "4450", EndCoordinate: "8118"},
		{Code: "a07SQ+", SetNumber: "1", StartCoordinate: "1067", EndCoordinate: "7724"},
		{Code: "a07SQ#", SetNumber: "1", StartCoordinate: "1067", EndCoordinate: "7724"},
		{Code: "*08AH#", SetNumber: "1"},
		{Code: "*07SQ#", SetNumber: "2", StartCoordinate: "1067", EndCoordinate: "7724"},
	}
	if err := f.Section(dvw.SectionScout).SetScoutRecords(rows); err != nil {
		t.Fatal(err)
	}
	s, err := AnalyzeSets(f, []int{1})
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []Report{ReportPlayers, ReportExtended} {
		t.Run(string(kind), func(t *testing.T) {
			t.Parallel()
			var output bytes.Buffer
			if err := WritePDFWithReport(&output, s, kind); err != nil {
				t.Fatal(err)
			}
			wantPages := 10
			if kind == ReportExtended {
				wantPages = 15
			}
			if got := pdfPageCount(output.Bytes()); got != wantPages {
				t.Fatalf("got %d pages, want %d", got, wantPages)
			}
			cmd := exec.Command(tool, "-layout", "-", "-")
			cmd.Stdin = &output
			content, err := cmd.Output()
			if err != nil {
				t.Fatal(err)
			}
			for _, required := range []string{"Player skill comparison", "Skill strengths and training review", "Small sample", "No actions", "Good and risk definitions"} {
				if !strings.Contains(string(content), required) {
					t.Fatalf("missing coaching content %q", required)
				}
			}
			directionPages := 0
			for page := range strings.SplitSeq(string(content), "\f") {
				text := strings.Join(strings.Fields(page), " ")
				if !strings.Contains(text, "- Directions") {
					continue
				}
				directionPages++
				if strings.Contains(text, "#8") || !strings.Contains(text, "Report scope: sets [1]") {
					t.Fatalf("wrong player or scope: %s", text)
				}
				want := []string{"n=2: 2 arrows; 0 start-only; 0 end-only; 0 unlocated", "n=0: 0 arrows; 0 start-only; 0 end-only; 0 unlocated"}
				if strings.Contains(text, "Home | #7") {
					want = []string{"n=2: 1 arrows; 1 start-only; 0 end-only; 0 unlocated", "n=1: 1 arrows; 0 start-only; 0 end-only; 0 unlocated"}
				}
				for _, coverage := range want {
					if !strings.Contains(text, coverage) {
						t.Fatalf("missing coverage %q: %s", coverage, text)
					}
				}
			}
			if directionPages != 2 {
				t.Fatalf("got %d direction pages, want 2", directionPages)
			}
		})
	}
}

func TestAllActionsInReports(t *testing.T) {
	t.Parallel()
	tool, err := exec.LookPath("pdftotext")
	if err != nil {
		t.Skip("pdftotext is unavailable")
	}
	f := dvw.NewFile()
	f.Section(dvw.SectionTeams).Lines = []dvw.Line{{Text: "1;Home;"}, {Text: "2;Away;"}}
	var records []dvw.ScoutRecord
	for _, code := range []string{"*01SQ-", "*01RH!", "*01AH+", "*01BH!", "*01DH-", "*01EH!", "*01FH-", "*$$DH+", "*01AH?"} {
		records = append(records, dvw.ScoutRecord{Code: code, SetNumber: "1"})
	}
	if err := f.Section(dvw.SectionScout).SetScoutRecords(records); err != nil {
		t.Fatal(err)
	}
	summary, err := Analyze(f)
	if err != nil {
		t.Fatal(err)
	}
	for _, report := range []Report{ReportDefault, ReportExtended, ReportPlayers} {
		t.Run(string(report), func(t *testing.T) {
			t.Parallel()
			var pdf bytes.Buffer
			if err := WritePDFWithReport(&pdf, summary, report); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(tool, "-raw", "-", "-")
			cmd.Stdin = &pdf
			output, err := cmd.Output()
			if err != nil {
				t.Fatal(err)
			}
			content := strings.Join(strings.Fields(string(output)), " ")
			for _, label := range []string{"Serve", "Reception", "Attack", "Block", "Dig", "Set", "Freeball", "Ungraded", "No opponent attack", "Blocked for reattack", "Invasion", "Perfect dig", "Poor set", "High set only"} {
				if !strings.Contains(content, label) {
					t.Errorf("missing %q in PDF", label)
				}
			}
			for _, oldLabel := range []string{"Skill / evaluation", "see team breakdowns", "Serve: / opponent", "= / - ! + #"} {
				if strings.Contains(content, oldLabel) {
					t.Errorf("obsolete code table or legend %q in PDF", oldLabel)
				}
			}
			if report != ReportPlayers {
				for _, label := range []string{"Unknown player", "All actions by player", "Breakpoint (serving)", "Sideout (receiving)"} {
					if !strings.Contains(content, label) {
						t.Errorf("missing %q in PDF", label)
					}
				}
			}
		})
	}
}

func TestExtendedCourtPoints(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, value string
		start, end  *CourtPoint
	}{
		{name: "outside grid", value: `{"start":{"x":6.3,"y":-4},"end":{"x":12,"y":25}}`, start: &CourtPoint{65.5, 108.5}, end: &CourtPoint{9.5 + 12.0/9*80, -22}},
		{name: "start only", value: `{"start":{"x":0,"y":18}}`, start: &CourtPoint{9.5, 9.5}},
		{name: "incomplete point", value: `{"start":{"x":1}}`},
		{name: "malformed extension", value: `{`},
		{name: "non-JSON payload", value: `vscout:2:{"start":{"x":0,"y":0}}`},
		{name: "unrelated reserved field", value: `other`},
		{name: "nonfinite point", value: `{"start":{"x":1e309,"y":0}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			start, end := extendedCourtPoints(tc.value)
			for label, pair := range map[string][2]*CourtPoint{"start": {start, tc.start}, "end": {end, tc.end}} {
				got, want := pair[0], pair[1]
				if got == nil || want == nil {
					if got != want {
						t.Errorf("%s: got %v, want %v", label, got, want)
					}
					continue
				}
				if math.Abs(got.X-want.X) > 1e-9 || math.Abs(got.Y-want.Y) > 1e-9 {
					t.Errorf("%s: got %+v, want %+v", label, got, want)
				}
			}
		})
	}
}

func TestExtendedCourtLocationsAfterSetFilter(t *testing.T) {
	t.Parallel()
	file := analysisFixture(t)
	records, err := file.Section(dvw.SectionScout).ScoutRecords()
	if err != nil {
		t.Fatal(err)
	}
	records[8].StartCoordinate = ""
	records[8].EndCoordinate = "7030"
	file.AddSection("3VSCOUTCOORDINATES").Lines = []dvw.Line{{Text: `1;9;{"start":{"x":6.3,"y":-4},"end":{"x":0,"y":0}}`}}
	if err := file.Section(dvw.SectionScout).SetScoutRecords(records); err != nil {
		t.Fatal(err)
	}
	summary, err := AnalyzeSets(file, []int{2})
	if err != nil {
		t.Fatal(err)
	}
	first := summary.Locations[0]
	if first.Start == nil || math.Abs(first.Start.Y-108.5) > 1e-9 {
		t.Fatalf("extended start lost: %+v", first.Start)
	}
	if first.End == nil || first.End.X != 29 || first.End.Y != 70 {
		t.Fatalf("standard endpoint must retain priority: %+v", first.End)
	}
}

func TestCourtChartFitsExtendedPositions(t *testing.T) {
	t.Parallel()
	data, err := courtChart([]LocatedContact{{Start: &CourtPoint{-90, -140}, End: &CourtPoint{180, 240}, Evaluation: "#"}})
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	shade := courtOutcomeColor("#")
	colored := 0
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			if color.RGBAModel.Convert(img.At(x, y)).(color.RGBA) != shade {
				continue
			}
			colored++
			if x < 4 || x >= 316 || y < 4 || y >= 576 {
				t.Fatalf("extended direction clipped at %d,%d", x, y)
			}
		}
	}
	if colored < 50 {
		t.Fatalf("extended direction missing: %d colored pixels", colored)
	}
}

func TestCourtChartPartialLocations(t *testing.T) {
	t.Parallel()
	start, end := &CourtPoint{49.5, 36.5}, &CourtPoint{49.5, 65}
	contacts := []LocatedContact{
		{Start: start, Evaluation: "+"},
		{End: end, Evaluation: "="},
		{},
	}
	coverage := countLocations(append(contacts, LocatedContact{Start: start, End: end}))
	if coverage != (locationCoverage{Complete: 1, StartOnly: 1, EndOnly: 1, Unlocated: 1}) {
		t.Fatalf("coverage excludes a location category: %+v", coverage)
	}
	data, err := courtChart(contacts)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	for _, check := range []struct {
		x, y int
		want color.RGBA
	}{
		{160, 362, courtOutcomeColor("+")},
		{156, 362, courtOutcomeColor("+")},
		{156, 206, courtOutcomeColor("=")},
		{160, 210, color.RGBA{248, 250, 252, 255}},
		// No direction is invented between these unrelated known points.
		{160, 320, color.RGBA{248, 250, 252, 255}},
	} {
		if got := color.RGBAModel.Convert(img.At(check.x, check.y)).(color.RGBA); got != check.want {
			t.Errorf("pixel %d,%d = %v, want %v", check.x, check.y, got, check.want)
		}
	}
	if contacts[0].End != nil || contacts[1].Start != nil {
		t.Fatal("drawing fabricated missing coordinates")
	}
}

func TestCourtOutcomeColorsRespectSkillAndUngradedContacts(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		contact LocatedContact
		want    color.RGBA
	}{
		{name: "blocked attack", contact: LocatedContact{Skill: "A", Evaluation: "/"}, want: courtOutcomeColor("=")},
		{name: "positive serve", contact: LocatedContact{Skill: "S", Evaluation: "/"}, want: courtOutcomeColor("+")},
		{name: "ungraded", contact: LocatedContact{Skill: "A", Evaluation: "~"}, want: color.RGBA{115, 115, 115, 255}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := courtContactColor(tc.contact); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}
