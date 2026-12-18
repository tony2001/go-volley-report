package volleyreport

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	dvw "github.com/tony2001/godvw"
)

// AnalyzeSets limits calculations to the supplied set numbers. An empty list
// includes all sets. The input file is not changed.
func AnalyzeSets(file *dvw.File, sets []int) (*Summary, error) {
	if file == nil {
		return nil, fmt.Errorf("nil DVW file")
	}
	if len(sets) == 0 {
		return Analyze(file)
	}
	selected := map[int]bool{}
	for _, set := range sets {
		if set < 1 || set > 5 {
			return nil, fmt.Errorf("invalid set number %d", set)
		}
		selected[set] = true
	}
	clone := *file
	clone.Sections = make([]*dvw.Section, len(file.Sections))
	for i, section := range file.Sections {
		copied := *section
		copied.Lines = append([]dvw.Line(nil), section.Lines...)
		clone.Sections[i] = &copied
	}
	scout := clone.Section(dvw.SectionScout)
	if scout == nil {
		return nil, fmt.Errorf("missing scouting section")
	}
	records, err := scout.ScoutRecords()
	if err != nil {
		return nil, err
	}
	var filtered []dvw.ScoutRecord
	for _, r := range records {
		set, _ := strconv.Atoi(r.SetNumber)
		if selected[set] {
			filtered = append(filtered, r)
		}
	}
	if err := scout.SetScoutRecords(filtered); err != nil {
		return nil, err
	}
	if section := clone.Section(dvw.SectionSet); section != nil {
		for i := range section.Lines {
			if !selected[i+1] {
				section.Lines[i].Text = "False;;;;;;"
			}
		}
	}
	for _, name := range []string{dvw.SectionPlayersHome, dvw.SectionPlayersVisiting} {
		if section := clone.Section(name); section != nil {
			for i := range section.Lines {
				cells := strings.Split(section.Lines[i].Text, ";")
				for set := 1; set <= 5 && set+2 < len(cells); set++ {
					if !selected[set] {
						cells[set+2] = ""
					}
				}
				section.Lines[i].Text = strings.Join(cells, ";")
			}
		}
	}
	result, err := Analyze(&clone)
	if err != nil {
		return nil, err
	}
	for set := range selected {
		result.SelectedSets = append(result.SelectedSets, set)
	}
	sort.Ints(result.SelectedSets)
	return result, nil
}
