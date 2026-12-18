package volleyreport

import (
	"testing"

	dvw "github.com/tony2001/godvw"
)

func TestPlayerBadge(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		player Player
		label  string
		style  lineupStyle
	}{
		{name: "starter", player: Player{Starting: [6]string{"3"}}, label: "3", style: lineupStarter},
		{name: "setter", player: Player{Starting: [6]string{"3"}, StartingSetter: [6]bool{true}}, label: "3", style: lineupSetter},
		{name: "substitute", player: Player{Starting: [6]string{"*"}, SubstitutedFor: [6][]int{{15}}}, label: "15", style: lineupSubstitute},
		{name: "multiple substitution targets", player: Player{Starting: [6]string{"*"}, SubstitutedFor: [6][]int{{4, 12}}}, label: "4,12", style: lineupSubstitute},
		{name: "unknown substitution target", player: Player{Starting: [6]string{"*"}}, label: ".", style: lineupSubstitute},
		{name: "libero", player: Player{Starting: [6]string{"*"}, Libero: true}, label: "L", style: lineupLibero},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			badge := playerBadge(tc.player, 1)
			if badge == nil || badge.label != tc.label || badge.style != tc.style {
				t.Fatalf("badge = %+v", badge)
			}
		})
	}
	if playerBadge(Player{}, 1) != nil {
		t.Fatal("nonparticipant has a badge")
	}
}

func TestAnalyzeLineups(t *testing.T) {
	t.Parallel()
	f := dvw.NewFile()
	f.Section(dvw.SectionTeams).Lines = []dvw.Line{{Text: "1;Home;"}, {Text: "2;Away;"}}
	f.Section(dvw.SectionPlayersHome).Lines = []dvw.Line{
		{Text: "0;1;1;3;;;;;;Starter;One;"},
		{Text: "0;2;2;*;;;;;;Substitute;Two;"},
	}
	lineup := [6]string{"3", "4", "1", "5", "6", "7"}
	rows := []dvw.ScoutRecord{
		// Provisional lineup updates must not identify the starting setter.
		{Code: "*z1>LUp", SetNumber: "1", HomePlayers: lineup, HomeSetterPosition: "1"},
		{Code: "*01SQ+", SetNumber: "1", HomePlayers: lineup, HomeSetterPosition: "3"},
		{Code: "*c01:02", SetNumber: "1"},
		{Code: "*C01.02", SetNumber: "1"},
		{Code: "*c02:01", SetNumber: "1"},
	}
	if err := f.Section(dvw.SectionScout).SetScoutRecords(rows); err != nil {
		t.Fatal(err)
	}
	s, err := Analyze(f)
	if err != nil {
		t.Fatal(err)
	}
	starter, sub := s.Teams[0].Players[0], s.Teams[0].Players[1]
	if !starter.StartingSetter[0] || starter.Starting[0] != "3" || len(starter.SubstitutedFor[0]) != 0 {
		t.Fatalf("starter: %+v", starter)
	}
	if len(sub.SubstitutedFor[0]) != 1 || sub.SubstitutedFor[0][0] != 1 {
		t.Fatalf("substitution: %+v", sub)
	}
}

func TestStartingSetterMissingLineup(t *testing.T) {
	t.Parallel()
	if _, ok := startingSetter([6]string{"1", "2", "3", "4", "5", ""}, "3"); ok {
		t.Fatal("partial lineup must not identify a setter")
	}
	if _, ok := startingSetter([6]string{"1", "2", "3", "4", "5", "6"}, "0"); ok {
		t.Fatal("unknown setter position must not identify a setter")
	}
}
