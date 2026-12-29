package volleyreport

import (
	"bytes"
	"encoding/xml"
	"math"
	"os/exec"
	"slices"
	"strconv"
	"testing"
)

func TestDecodedActionValues(t *testing.T) {
	t.Parallel()
	stats := SkillStats{Total: 58, Evaluations: [7]int{2, 3, 5, 7, 11, 13, 17}}
	for _, tc := range []struct {
		name  string
		skill int
		want  []string
	}{
		{name: "serve", skill: 0, want: []string{"58", "13", "3", "11", "7", "5", "2", "17"}},
		{name: "reception", skill: 1, want: []string{"58", "13", "11", "7", "5", "3", "2", "17"}},
		{name: "attack", skill: 2, want: []string{"58", "13", "11", "7", "5", "3", "2", "17"}},
		{name: "block replay evaluations combined", skill: 3, want: []string{"58", "13", "11", "12", "3", "2", "17"}},
		{name: "dig", skill: 4, want: []string{"58", "13", "11", "7", "5", "3", "2", "17"}},
		{name: "poor set evaluations combined", skill: 5, want: []string{"58", "13", "11", "7", "8", "2", "17"}},
		{name: "freeball", skill: 6, want: []string{"58", "13", "11", "7", "5", "3", "2", "17"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			for _, players := range []bool{false, true} {
				want := slices.Clone(tc.want)
				if players {
					want = append([]string{"#7 Player"}, want...)
				}
				got := actionValues("#7 Player", stats, tc.skill, players)
				if !slices.Equal(got, want) {
					t.Errorf("players=%t: values = %v, want %v", players, got, want)
				}
				widths := actionWidths(tc.skill, players)
				if len(widths) != len(want) {
					t.Fatalf("%d widths for %d values", len(widths), len(want))
				}
				width := 0
				for _, n := range widths {
					width += n
				}
				if width != reportGridSize {
					t.Errorf("table width = %d, want %d", width, reportGridSize)
				}
			}
			total := 0
			for _, value := range tc.want[1:] {
				n, _ := strconv.Atoi(value)
				total += n
			}
			if total != stats.Total {
				t.Errorf("outcomes sum to %d, want %d", total, stats.Total)
			}
		})
	}
}

func TestPlayerSkillsKeepFixedPositionsWithZeros(t *testing.T) {
	t.Parallel()
	tool, err := exec.LookPath("pdftotext")
	if err != nil {
		t.Skip("pdftotext is unavailable")
	}
	one := SkillStats{Total: 1, Errors: 1, Evaluations: [7]int{1}}
	full := Player{Number: 1, Name: "Full", Serve: one, Reception: one, Attack: one, Block: one, Dig: one, Set: one, Freeball: one}
	partial := Player{Number: 2, Name: "ServeOnly", Serve: one}
	summary := &Summary{Sets: []SetInfo{{Number: 1}}}
	summary.Teams[0] = Team{Name: "Home", Players: []Player{full, partial}}
	var pdf bytes.Buffer
	if err := WritePDFWithReport(&pdf, summary, ReportPlayers); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(tool, "-bbox", "-", "-")
	cmd.Stdin = &pdf
	output, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	type word struct {
		X    float64 `xml:"xMin,attr"`
		Y    float64 `xml:"yMin,attr"`
		Text string  `xml:",chardata"`
	}
	var document struct {
		Pages []struct {
			Words []word `xml:"word"`
		} `xml:"body>doc>page"`
	}
	if err := xml.Unmarshal(output, &document); err != nil {
		t.Fatal(err)
	}
	if len(document.Pages) != 5 {
		t.Fatalf("got %d pages, want a comparison page plus one profile and one details page per player", len(document.Pages))
	}
	positions := func(page int) map[string]word {
		found := map[string]word{}
		for _, w := range document.Pages[page].Words {
			if previous, exists := found[w.Text]; !exists || w.Y < previous.Y {
				found[w.Text] = w
			}
		}
		return found
	}
	first, second := positions(1), positions(3)
	for _, skill := range []string{"Serve", "Reception", "Attack", "Block", "Dig", "Set", "Freeball"} {
		a, ok := first[skill]
		b, other := second[skill]
		if !ok || !other {
			t.Errorf("skill %s missing from a player profile", skill)
			continue
		}
		if math.Abs(a.X-b.X) > .01 || math.Abs(a.Y-b.Y) > .01 {
			t.Errorf("%s changed position: %+v vs %+v", skill, a, b)
		}
	}
	zeros := 0
	for _, w := range document.Pages[3].Words {
		if w.Text == "0" {
			zeros++
		}
	}
	if zeros < 35 {
		t.Fatalf("zero-contact skills lack explicit zero counts: %d zeros", zeros)
	}
}

func TestActionHighlights(t *testing.T) {
	t.Parallel()
	stats := func(kills, errors int) SkillStats {
		return SkillStats{Total: 10, Evaluations: [7]int{errors, 0, 10 - kills - errors, 0, 0, kills}}
	}
	table := &teamSkillTable{Skill: 2, Players: []skillTablePlayer{
		{Name: "Best", Stats: stats(8, 0)},
		{Name: "Middle", Stats: stats(5, 2)},
		{Name: "Worst", Stats: stats(0, 5)},
		{Name: "Tied", Stats: stats(0, 5)},
		{Name: "Unused"},
		{Name: "Ungraded", Stats: SkillStats{Total: 50, Evaluations: [7]int{0, 0, 0, 0, 0, 0, 50}}},
		{Name: "Unknown", Stats: stats(10, 0), Unassigned: true},
	}}
	colors := table.highlights()
	// Attack columns: player, contacts, kill, good, reattack, dug, blocked, error, ungraded.
	if colors[0][2] != &goodCell || colors[2][2] != &badCell || colors[3][2] != &badCell {
		t.Fatal("kill extremes or tied zero counts were not highlighted")
	}
	if colors[0][7] != &goodCell || colors[2][7] != &badCell || colors[1][7] != &neutralCell {
		t.Fatal("error extremes were not highlighted correctly")
	}
	for _, i := range []int{4, 5, 6} {
		for _, color := range colors[i] {
			if color != &neutralCell {
				t.Fatalf("ineligible row %d was highlighted", i)
			}
		}
	}
	for i := range colors {
		for _, j := range []int{0, 1, 3, 4, 5, 6, 8} {
			if colors[i][j] != &neutralCell {
				t.Fatalf("neutral/equal outcome row %d column %d was highlighted", i, j)
			}
		}
	}
}
