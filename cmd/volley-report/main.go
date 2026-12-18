package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"os"

	report "github.com/tony2001/go-volley-report"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	output := flag.String("o", "report.pdf", "output PDF path")
	reportType := flag.String("report", string(report.ReportDefault), "report layout: default, extended, rotations, players, court, setter")
	encoding := flag.String("encoding", "utf-8", "input encoding: utf-8, windows-1250, windows-1252, iso-8859-1")
	flag.Parse()
	if flag.NArg() != 1 {
		return errors.New("usage: volley-report [-report default|extended|rotations|players|court|setter] [-o report.pdf] [-encoding utf-8] match.dvw")
	}
	data, err := os.ReadFile(flag.Arg(0))
	if err != nil {
		return err
	}
	// Render before creating the output so invalid input cannot truncate a PDF.
	var buffer bytes.Buffer
	summary, err := report.GeneratePDF(bytes.NewReader(data), &buffer, report.Options{
		Report:   report.Report(*reportType),
		Encoding: report.InputEncoding(*encoding),
	})
	if err != nil {
		return err
	}
	for _, warning := range summary.Warnings {
		fmt.Fprintln(os.Stderr, warning)
	}
	return os.WriteFile(*output, buffer.Bytes(), 0o600)
}
