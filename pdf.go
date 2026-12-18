package volleyreport

import (
	"errors"
	"fmt"
	"io"
)

const (
	// ReportDefault selects the current indoor match-summary layout.
	ReportDefault Report = "default"
	// ReportExtended adds per-set charts and player statistics pages to the match summary.
	ReportExtended Report = "extended"
	// ReportRotations shows sideout and breakpoint counts by set and setter position.
	ReportRotations Report = "rotations"
	// ReportPlayers shows individual player pages without the match summary.
	ReportPlayers Report = "players"
	// ReportCourt shows serve and attack directions and zone counts.
	ReportCourt Report = "court"
	// ReportSetter shows recorded setter-to-attacker distributions.
	ReportSetter Report = "setter"
)

// Report identifies a PDF report layout.
type Report string

// WritePDF renders the default report layout.
func WritePDF(w io.Writer, summary *Summary) error {
	return WritePDFWithReport(w, summary, ReportDefault)
}

// WritePDFWithReport renders summary with the requested report layout.
// An empty report name selects ReportDefault.
func WritePDFWithReport(w io.Writer, summary *Summary, report Report) error {
	if w == nil {
		return errors.New("nil PDF output")
	}
	if report == "" {
		report = ReportDefault
	}
	switch report {
	case ReportDefault:
		return writeDefaultPDF(w, summary)
	case ReportRotations, ReportPlayers, ReportCourt, ReportSetter:
		return writeAnalysisPDF(w, summary, report)
	case ReportExtended:
		return writeExtendedPDF(w, summary)
	default:
		return fmt.Errorf("unsupported report %q", report)
	}
}
