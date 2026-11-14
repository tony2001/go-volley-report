package volleyreport

import (
	"fmt"
	"io"
)

// Report identifies a PDF report layout.
type Report string

const (
	// ReportDefault selects the current indoor match-summary layout.
	ReportDefault Report = "default"
)

// WritePDF renders the default report layout.
func WritePDF(w io.Writer, summary *Summary) error {
	return WritePDFWithReport(w, summary, ReportDefault)
}

// WritePDFWithReport renders summary with the requested report layout.
// An empty report name selects ReportDefault.
func WritePDFWithReport(w io.Writer, summary *Summary, report Report) error {
	if report == "" {
		report = ReportDefault
	}
	switch report {
	case ReportDefault:
		return writeDefaultPDF(w, summary)
	default:
		return fmt.Errorf("unsupported report %q", report)
	}
}
