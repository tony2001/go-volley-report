package main

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	dvw "github.com/tony2001/godvw"
)

// run uses the standard flag package, so each test restores the process globals.
func runWithArgs(t *testing.T, args ...string) error {
	t.Helper()
	originalArgs, originalFlags := os.Args, flag.CommandLine
	t.Cleanup(func() { os.Args, flag.CommandLine = originalArgs, originalFlags })
	os.Args = append([]string{"volley-report"}, args...)
	flag.CommandLine = flag.NewFlagSet("volley-report", flag.ContinueOnError)
	return run()
}

func writeMatch(t *testing.T) string {
	t.Helper()
	file := dvw.NewFile()
	file.Section(dvw.SectionTeams).Lines = []dvw.Line{{Text: "1;Home;"}, {Text: "2;Away;"}}
	if err := file.Section(dvw.SectionScout).SetScoutRecords([]dvw.ScoutRecord{
		{Code: "*01SQ#", SetNumber: "1"},
		{Code: "*p01:00", SetNumber: "1"},
	}); err != nil {
		t.Fatal(err)
	}
	data, err := file.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	input := filepath.Join(t.TempDir(), "match.dvw")
	if err := os.WriteFile(input, data, 0600); err != nil {
		t.Fatal(err)
	}
	return input
}

func TestRunReports(t *testing.T) {
	input := writeMatch(t)
	for _, report := range []string{"default", "extended", "players", "rotations", "court", "setter"} {
		t.Run(report, func(t *testing.T) {
			output := filepath.Join(t.TempDir(), "report.pdf")
			if err := runWithArgs(t, "-report", report, "-o", output, input); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(output)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.HasPrefix(data, []byte("%PDF-")) || !bytes.Contains(data, []byte("%%EOF")) {
				t.Fatal("output is not a complete PDF")
			}
		})
	}
}

func TestRunPreservesOutputOnFailure(t *testing.T) {
	validInput := writeMatch(t)
	invalidInput := filepath.Join(t.TempDir(), "invalid.dvw")
	if err := os.WriteFile(invalidInput, []byte("invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, input string
		flags       []string
	}{
		{"invalid input", invalidInput, nil},
		{"missing input", filepath.Join(t.TempDir(), "missing.dvw"), nil},
		{"unknown report", validInput, []string{"-report", "invalid"}},
		{"unknown encoding", validInput, []string{"-encoding", "invalid"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			output := filepath.Join(t.TempDir(), "existing.pdf")
			original := []byte("existing report must survive")
			if err := os.WriteFile(output, original, 0600); err != nil {
				t.Fatal(err)
			}
			args := append([]string{"-o", output}, tc.flags...)
			if err := runWithArgs(t, append(args, tc.input)...); err == nil {
				t.Fatal("expected failure")
			}
			data, err := os.ReadFile(output)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(data, original) {
				t.Fatal("failed generation changed the existing output")
			}
		})
	}
}

func TestRunUsageAndOutputFailure(t *testing.T) {
	t.Run("usage", func(t *testing.T) {
		if err := runWithArgs(t); err == nil || !strings.Contains(err.Error(), "usage:") {
			t.Fatalf("got %v, want usage error", err)
		}
	})
	t.Run("cannot write output", func(t *testing.T) {
		if err := runWithArgs(t, "-o", t.TempDir(), writeMatch(t)); err == nil {
			t.Fatal("expected output write failure")
		}
	})
}

func TestRunReportsWarnings(t *testing.T) {
	file := dvw.NewFile()
	file.Section(dvw.SectionTeams).Lines = []dvw.Line{{Text: "1;Home;"}, {Text: "2;Away;"}}
	if err := file.Section(dvw.SectionScout).SetScoutRecords([]dvw.ScoutRecord{{Code: "*01SQ~", SetNumber: "1"}, {Code: "*p01:00", SetNumber: "1"}}); err != nil {
		t.Fatal(err)
	}
	data, err := file.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	input, output := filepath.Join(dir, "warnings.dvw"), filepath.Join(dir, "report.pdf")
	if err := os.WriteFile(input, data, 0600); err != nil {
		t.Fatal(err)
	}
	warnings, err := os.CreateTemp(dir, "warnings-*.log")
	if err != nil {
		t.Fatal(err)
	}
	original := os.Stderr
	os.Stderr = warnings
	t.Cleanup(func() { os.Stderr = original; warnings.Close() })
	if err := runWithArgs(t, "-o", output, input); err != nil {
		t.Fatal(err)
	}
	messages, err := os.ReadFile(warnings.Name())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(messages), "evaluation") {
		t.Fatalf("missing evaluation diagnostic: %s", messages)
	}
}
