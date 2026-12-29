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

The default report starts with the match overview and an observed-rate
comparison, then adds team breakdowns
covering **every recorded skill**: serve, reception, attack, block, dig, set,
and freeball. Each skill has its own table with full outcome names, such as
"Blocked for reattack", "Perfect pass", and "No opponent attack". No evaluation
code legend is needed. Evaluations with the same meaning share one column
(block replay outcomes and poor sets). Every contact counts once, and outcome
counts sum to Contacts. Ungraded includes missing or unrecognized evaluations.
Player skill tables use compact blocks with outcome names, counts, and shares.
All seven skills keep the same positions and show zeros when unused.
Per-set and rally details have a separate page to keep player profiles comparable. Team tables use aligned
numeric columns, light row shading, and a separate total row. Unknown-player
contacts have their own row and remain in team totals. Large breakdowns continue
onto additional pages.

Use `-report extended` for the same overview and team breakdowns plus per-set
score charts and individual player pages. Player pages include all seven
skills and every grade, named match rates, per-set skill splits (including
blocked attacks and attack efficiency), and serve/reception rally results by
set and setter position. Set charts share the same lead scale; a deciding set's
plotted area can end earlier. The horizontal axis is point-record order, not
elapsed time.

Both `players` and `extended` include a comparison matrix for each team and a
strengths/training review on every player profile. The matrix keeps the same
seven skill columns, shows good/risk rates among graded contacts, and displays
an ungraded count only when ungraded contacts exist. Outcome groups are decoded below the matrix.
Green highlights strength signals, red training signals, and grey mixed
signals against the pooled named teammates, excluding the player being assessed.
Unknown-player contacts are excluded from this peer baseline.

Signals require at least 10 graded contacts and 80% grading coverage for both
player and peers. A strength signal requires a good rate at least 10 percentage
points higher with no higher risk rate; a training signal requires a risk rate
at least 10 points higher with no higher good rate. Other differences of at
least 10 points are mixed. These are descriptive screening rules, not statistical
tests or universal coaching targets. All skills remain visible when samples are
small or missing. Review items name the most frequent recorded risk outcome;
roles, opponents, and rotations still require a coach's interpretation.

The overview uses ace rate and perfect reception rate rather than unnamed
serve/reception efficiency formulas. Positive reception includes `+` and `#`;
perfect reception includes `#` only. Dig, set, and freeball positive counts
include both `+` and `#`. Attack efficiency is
`(kills - errors - blocked attacks) / attacks`. Team rally tables show the
numerators and denominators for breakpoint and sideout rates. Breakpoint rate
is wins / served rallies; sideout rate is wins / receiving rallies, including
opponent service errors. Reception win rate uses only rallies with a recorded
reception and is labeled separately as `RecW%`.

Set durations use the recorded duration when available. Otherwise, `~` marks
an estimate from the first and last timestamped rally events in that set,
including midnight crossings. When wall-clock times are missing, video timestamps
provide the fallback if the set uses one video file. Independent video timelines
are never subtracted from each other. Partial files yield only their observed span.
Contact timestamps may be out of order; estimates use their earliest and latest
values. Missing or identical timestamps leave the duration unavailable.

Overview set points count validated single-point rallies. `Other` is the
residual after recorded aces, kills, and block kills; it is not an independently
scouted opponent-error count. An inconsistent residual is shown as `-`.
Score corrections and unfinished rallies do not enter rally rates, but their
contacts remain in the skill tables. Match totals also retain contacts with
missing set numbers, so they can differ from the sum of set rows.

## Reading the comparisons

The observed-rate page asks how recorded team outcomes compare over the listed
sets. Paired bars share a 0–100% axis; blue identifies home and orange identifies
away. Every value includes its numerator and denominator. Zero outcomes with
known attempts show 0%; absent opportunities show “No attempts” and no bar.
Rally rates pool eligible rallies, rather than averaging set percentages.

Evaluation coverage appears before the comparison and by skill below it.
Skill rates divide recorded outcomes by all recorded contacts, including
ungraded contacts. Ungraded outcomes remain unknown. Unequal grading can make
these observed shares unsuitable for performance comparisons. The reports
make no significance or population-performance claim; sampling uncertainty
is not estimated because contacts and rallies can be dependent.

Player rates use the same event/attempt format and include the team's pooled
rate as a baseline. The team includes the player and unknown-player contacts.
Court panels share one spatial scale across the report. Known starts are
rotated to face upward; end-only points retain their recorded orientation.
Every chart page includes sport, available competition/date, reported sets,
and its recorded-contact or point-record sample size.

To reproduce a report, use the same DVW, set selection, and report mode. The
comparison is drawn as PDF vectors in `pdf_comparison.go`; score and court
plots are rendered in `pdf_chart.go` and `pdf_analysis.go`. No external sports
data or inferred locations are added.

## Focused reports

Use `-report rotations`, `players`, `court`, or `setter` for focused reports.

- `rotations`: points won and lost, sideouts and breakpoints by team, set,
  and setter position. Each rate includes its numerator and denominator.
  Unknown positions appear as `?`.
- `players`: individual player pages without the match summary. Players with
  at least one recorded location also get serve and attack location charts.
  The `extended` report includes these direction pages too.
- `court`: serve and attack arrows, results, start/end zone counts, and
  location coverage. The reader also accepts go-vscout’s `[3VSCOUTCOORDINATES]` extension
  section for exact metre-based positions outside the DVW
  grid. Charts expand to include those positions. Other DVW readers may ignore
  this extension. Complete locations draw arrows; start-only positions draw
  crosses, and end-only positions draw squares. Unlocated contacts remain in
  coverage counts. Each direction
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
statistics; missing or unrecognized evaluations count in contacts and the
Ungraded column. They contribute no winner or error. Both produce
warnings, which are printed to stderr. Malformed DVW input still stops
generation.

This implements the indoor report structure, not full volleyreport parity.
It includes rotation, sideout, breakpoint, residual-point and inferred
attack-phase statistics. Lineup badges distinguish starting positions (dark),
starting setters (white with an outline), and substitution targets (gray with
an outline). Libero badges are gray; a dot marks an unknown substitution target.
Starting setters require a complete six-player lineup and a valid setter
position; substitution targets come from `c`/`C` events with `:` or `.` separators.
Timeouts appear as gray clock symbols on the score chart, above the filled
area for home-team timeouts and below it for visiting-team timeouts. Markers
use the last recorded score and do not add a rally.
Chart annotations show raw set counts without performance thresholds. Symbols
stack vertically at their recorded point positions. Annotations summarize
whole sets rather than the reference's within-set blocks.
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

Overview tables highlight column extremes within each team: red for the most
errors/blocked attacks or the fewest positive outcomes; green for the opposite
extremes. Ties share the colour. Intermediate values, identical columns, volume,
and totals stay grey. Players without attempts in a skill do not compete for its
lowest result. Skill comparisons require 80% grading; percentage comparisons also
require 20 attempts per row. Players are compared with players, sets with sets.
Counts reflect opportunity and are review flags, not player ability ratings.

The "All actions by player" tables use the same best/worst highlighting for
favorable and adverse outcome counts. Intermediate outcomes, Contacts, Ungraded,
unknown-player rows and team totals stay neutral. Comparisons require 80% grading,
exclude players without contacts in the skill, and retain tied extremes.

Player profile outcome counts share the exact teammate highlights used in the
"All actions by player" tables. Per-set skill and rally tables highlight the
player's best/worst sets using the same eligibility and tie rules. Volume,
intermediate outcomes, ungraded contacts and totals remain neutral; all seven
skills retain their fixed positions and zero counts.

Player and extended reports add error-review pages for players with recorded
errors or blocked attacks. Each row gives the skill, decoded outcome, set,
rally number and closing score (home-away), video filename (without directory paths), and whole-second source action
timestamp. Rally number is the sum of the closing scores. Unknown closing
points, score jumps, corrections and unfinished rallies are marked Unknown;
missing timestamps remain unavailable. Set filters also apply to review lists.
Pages repeat their title and column headings after every 30 actions.
