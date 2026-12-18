package volleyreport

import (
	"fmt"
	"io"
	"unicode/utf8"

	dvw "github.com/tony2001/godvw"
	"golang.org/x/text/encoding/charmap"
)

// InputEncoding selects the character encoding of the DVW text.
type InputEncoding string

const (
	// EncodingUTF8 decodes UTF-8 DVW text.
	EncodingUTF8 InputEncoding = "utf-8"
	// EncodingWindows1250 decodes Central European legacy DVW text.
	EncodingWindows1250 InputEncoding = "windows-1250"
	// EncodingWindows1252 decodes Western European legacy DVW text.
	EncodingWindows1252 InputEncoding = "windows-1252"
	// EncodingISO88591 decodes ISO-8859-1 DVW text.
	EncodingISO88591 InputEncoding = "iso-8859-1"
)

// Options controls the text encoding used to read the DVW input.
// An empty Encoding selects EncodingUTF8.
type Options struct {
	// Sets limits the report to these set numbers. Empty includes all sets.
	Sets []int
	// Report selects the PDF layout; empty selects ReportDefault.
	Report Report
	// Encoding selects the input text encoding; empty selects EncodingUTF8.
	Encoding InputEncoding
}

// GeneratePDF reads a DVW document, analyzes the match, and writes its PDF report.
// It returns the summary so callers can inspect diagnostics and match statistics.
// The output writer is not touched unless input decoding and analysis succeed.
func GeneratePDF(input io.Reader, output io.Writer, options Options) (*Summary, error) {
	if input == nil {
		return nil, fmt.Errorf("nil DVW input")
	}
	if output == nil {
		return nil, fmt.Errorf("nil PDF output")
	}
	encoding := options.Encoding
	if encoding == "" {
		encoding = EncodingUTF8
	}
	data, err := io.ReadAll(input)
	if err != nil {
		return nil, fmt.Errorf("read DVW input: %w", err)
	}
	data, err = decodeInput(data, encoding)
	if err != nil {
		return nil, err
	}

	file, err := dvw.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("parse DVW input: %w", err)
	}
	summary, err := AnalyzeSets(file, options.Sets)
	if err != nil {
		return nil, fmt.Errorf("analyze match: %w", err)
	}
	if err := WritePDFWithReport(output, summary, options.Report); err != nil {
		return nil, err
	}
	return summary, nil
}

func decodeInput(data []byte, encoding InputEncoding) ([]byte, error) {
	switch encoding {
	case EncodingUTF8:
		if !utf8.Valid(data) {
			return nil, fmt.Errorf("input is not UTF-8; select a legacy DVW encoding")
		}
		return data, nil
	default:
		charset, ok := inputCharset(encoding)
		if !ok {
			return nil, fmt.Errorf("unsupported encoding %q", encoding)
		}
		decoded, err := charset.NewDecoder().Bytes(data)
		if err != nil {
			return nil, fmt.Errorf("decode %s DVW input: %w", encoding, err)
		}
		return decoded, nil
	}
}

func inputCharset(encoding InputEncoding) (*charmap.Charmap, bool) {
	switch encoding {
	case EncodingWindows1250:
		return charmap.Windows1250, true
	case EncodingWindows1252:
		return charmap.Windows1252, true
	case EncodingISO88591:
		return charmap.ISO8859_1, true
	default:
		return nil, false
	}
}
