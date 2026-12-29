# go-volley-report

Generate a volleyball match-summary PDF from a DataVolley `.dvw` file using
`github.com/tony2001/godvw` and Maroto v2.

```sh
GOCACHE=/tmp/go-volleyreport-build-cache go install ./cmd/volley-report
volley-report -encoding windows-1250 -o report.pdf \
  -report default \
  testdata/\&190301_kats_beds.dvw
```

To build a standalone executable without installing it:

```sh
GOCACHE=/tmp/go-volleyreport-build-cache go build -o /tmp/volley-report ./cmd/volley-report
/tmp/volley-report -encoding windows-1250 -o report.pdf \
  -report default \
  testdata/\&190301_kats_beds.dvw
```

Sample DVW files are included in `testdata/`.

Use `-report extended` to keep the match tables on page one, put one score
chart per set on page two, and add one statistics page per rostered player.
Player pages include skill totals, outcome pie charts, match rates,
per-set skill splits, and serve/reception rally results by set and setter position.
Charts retain the same scale; a shorter set's plotted area ends earlier.
Block efficiency is `(block kills - block errors) / recorded block contacts`.

## Focused reports

Use `-report rotations`, `players`, `court`, or `setter` for focused reports.

- `rotations`: points won and lost, sideouts and breakpoints by team, set,
  and setter position. Each rate includes its numerator and denominator.
  Unknown positions appear as `?`.
- `players`: individual player pages without the match summary. Players with
  complete locations also get a page with serve and attack direction charts.
  The `extended` report includes these direction pages too.
- `court`: serve and attack arrows, results, start/end zone counts, and
  location coverage. Missing coordinates are not plotted. Each direction
  rotates to put its start in the lower half. Plots retain the space outside
  the court in the DVW grid. Zone counts use recorded codes.
- `setter`: attack choices by team, set, setter, rotation, reception grade,
  attacker, zone, and combination. Each row includes attempts, share, kills,
  errors, blocked attacks, and efficiency. Attribution requires an immediately
  preceding set by the same team. Unknown setters remain unknown. Share uses
  all attempts in the same set, setter, rotation, and reception context.

The Go API accepts `Options.Sets` to select sets. `AnalyzeSets` applies the
same filter to an existing godvw file without changing it. An empty set list
includes all sets. Set filters retain original match-result metadata and add
a scope note. `Summary.Locations`, `Distribution`, and `RotationPeriods`
also support application previews. Input diagnostics remain available in
`Summary.Warnings` and CLI output; all PDF layouts omit them.

These reports use recorded contacts and outcomes. They do not claim numerical
parity with DataVolley attack-phase classification.

## Install

Go 1.26.1 or newer is required.

To use the library from another Go project, run this in that project's module:

```sh
go get github.com/tony2001/go-volley-report@latest
```

To install the `volley-report` command from GitHub:

```sh
go install github.com/tony2001/go-volley-report/cmd/volley-report@latest
```

To install the command from a local clone, run this from the repository root:

```sh
go install ./cmd/volley-report
```

Go installs the binary in `$(go env GOPATH)/bin`. Add that directory to your
`PATH` if the command is not found.

The default input encoding is UTF-8. For legacy files select `windows-1250`,
`windows-1252`, or `iso-8859-1` explicitly; the DVW encoding label is not always
reliable. Embedded DataVolley Unicode tokens in team and player names are
decoded separately. Scouting evaluations use the default DataVolley
convention.

## Go API

Use `GeneratePDF` to read, analyze, and render a DVW report in one call. It
returns the summary, including any parser warnings:

```go
package main

import (
	"bytes"
	"os"

	"github.com/tony2001/go-volley-report"
)

func generate(inputPath, outputPath string) error {
	input, err := os.Open(inputPath)
	if err != nil {
		return err
	}
	defer input.Close()

	var pdf bytes.Buffer
	summary, err := volleyreport.GeneratePDF(input, &pdf, volleyreport.Options{
		Report:   volleyreport.ReportDefault,
		Encoding: volleyreport.EncodingWindows1250,
	})
	if err != nil {
		return err
	}
	for _, warning := range summary.Warnings {
		println(warning)
	}
	return os.WriteFile(outputPath, pdf.Bytes(), 0o644)
}
```

The PDF follows the indoor `ov1` report structure: match result and metadata,
grouped player tables with starting positions, staff, per-set statistics and
team totals, a central score-difference chart, and rotation and attack-phase
panels. Percentages with no attempts appear as `-`.
Scoring points are aces + winning attacks + winning blocks. Attack efficiency
is `(kills - errors - blocked attacks) / attacks`. Positive reception includes
`+` and `#`; perfect reception includes only `#`. Unknown-player contacts count
in team totals and produce warnings. Unknown skills are omitted from skill
statistics; unknown evaluations are counted as neutral contacts. Both produce
warnings, which are printed to stderr. Malformed DVW input still stops
generation.

This implements the indoor report structure, not full volleyreport parity.
It includes rotation, sideout, breakpoint, opponent-error and inferred
attack-phase statistics. Lineup badges distinguish starting positions (dark),
starting setters (white with an outline), and substitution targets (gray with
an outline). Libero badges are gray; a dot marks an unknown substitution target.
Starting setters require a complete six-player lineup and a valid setter
position; substitution targets come from `c`/`C` events with `:` or `.` separators.
Timeouts appear as gray clock symbols on the score chart, above the filled
area for home-team timeouts and below it for visiting-team timeouts. Markers
use the last recorded score and do not add a rally.
Chart statistics use the reference report's green/red performance thresholds
and confidence check; insufficient samples stay neutral. Annotations currently
summarize whole sets rather than the reference's within-set blocks.
It does not yet implement within-set chart annotations,
player ratings, or the beach report. Attack-phase
classification is inferred from contact order and is not numerically identical
to datavolley's classification. Roster entries without participation metadata
or a tracked contact are omitted. Scores use point records when available,
with `[3SET]` metadata as fallback; partial matches stay partial.
Large rosters and long names may require additional pages. Score charts are
PNG images; text and tables remain PDF text. Embedded Roboto Condensed covers
common European scripts, not every Unicode script or complex-script shaping.

See [the design assessment](docs/assessment.md) for the reference analysis and
PDF library decision, [the same match as the upstream README](examples/reference-match.pdf),
and [a five-set sample](examples/match-summary.pdf).

```sh
GOCACHE=/tmp/go-volleyreport-build-cache go test ./...
GOCACHE=/tmp/go-volleyreport-build-cache go vet ./...
```

Roboto Condensed was designed by Christian Robertson and is distributed under
the [Apache 2.0 license](fonts/LICENSE-2.0.txt). The font was obtained from
the volleyreport distribution; the bold variant comes from googlefonts/roboto.
The Go implementation is independently written.
