# DVW report and PDF library assessment

Inspected 2026-11-13: openvolley/volleyreport source (`R/vr_match_summary.R`,
`R/content.R`, `R/indicators.R`, `R/plots.R`, and the R Markdown templates),
local `../godvw`, and Maroto v2 documentation and source.

## Reference report

[volleyreport](https://github.com/openvolley/volleyreport) is an R reporting
layer over datavolley, not a DVW parser. The
[match-summary API](https://volleyreport.openvolley.org/reference/vr_match_summary.html)
supports a standard FIVB-style report and `ov1`, with player statistics,
set summaries, rotations, and optional plots and ratings. Its PDF pipeline
renders HTML through webshot or pagedown/Chrome. For paged PDF output it can
retry at smaller font sizes to fit one page.

Its source separates report content, indicators, plotting, and rendering.
That separation translates well to Go: parse using godvw, build a summary
model, then render it. Directly translating the R template would miss the
analytics supplied by datavolley and its supporting packages.

The difficult work is statistical context: reconstructing rallies, identifying
the serving team, attaching the pre-rally rotation and lineup, handling
substitutions and incomplete scouting, and distinguishing first-ball attack
from transition. Point records are authoritative for the recorded score;
contact winners alone do not account for all points. Expected sideout and
breakpoint estimates require comparison matches. They cannot be derived from
one DVW file alone in the same way as simple skill percentages.

## godvw integration

The local package already provides `Read`/`Parse`, `MatchMetadata`,
`Section.ScoutRecords`, and `ParseScoutCodeWithOptions`. Decoded codes expose
team, jersey, skill, evaluation, zones, score events, substitution events,
and rotation events. Scout rows expose setter positions and lineups.

Team and roster metadata still require interpreting positional section cells;
the report reads team name from cell 2, roster jersey from cell 2, surname
from cell 10, and given name from cell 11 (one-based). The implementation
does not change godvw. It decodes input text before parsing because godvw
deliberately preserves legacy bytes rather than transcoding them.

Rotation reporting uses pre-rally setter positions from the serve record,
including both teams' positions when an ace has no reception record. Unknown
rotations are accumulated separately and omitted from the P1–P6 panels.
Rally rates use only consecutive single-point score events. Missing serves
and score corrections do not invent serving-team outcomes.

The initial implementation was a basic statistics sheet and did not reproduce
the reference's visual structure. It was revised after directly inspecting
`man/figures/README-example.png` and `README-example-beach.png`. The indoor
layout now includes the four-part header, grouped striped player tables,
lineup columns, staff and per-set summaries, a central filled score-difference
chart, and bottom rotation/attack-phase/legend panels. The same
Braslovče–Nova KBM fixture used in the upstream README is included as a PDF
for visual comparison. Lineup badges now distinguish starting positions,
starting setters, substitution targets, and liberos. Starting setters come
from the first complete contact-row lineup with a valid setter position;
provisional lineup-update rows are ignored. Substitution targets come from
`c`/`C` events, preserve distinct replaced-player numbers, and leave returning
starters' original position badges intact. This is not a pixel-exact
reproduction: within-set chart annotation blocks are still absent. Timeout
clock symbols are shown after the last recorded point, above the score area
for the home team and below it for the visiting team, with a clock key in the
chart. The beach layout is not implemented.
Chart-statistic colors reproduce the reference's `frac2col` thresholds,
three-attempt special case, and confidence gate. The confidence interval uses
the same continuity-corrected 95% Wilson calculation as R's `prop.test`, with
tests checked against values from the installed R implementation. Colors apply
to the current per-set annotations; within-set block summaries remain absent.

The attack-phase panel uses contact-order inference. Its totals differ from
the upstream example and must not be described as datavolley-equivalent.
Simple player and set skill counts were compared visually with the example;
full automatic numerical parity against R remains unverified.

## Maroto decision

**Maroto fits this report.** Its row/column layout handles compact statistics
tables; configurable grid size avoids restricting a 17-column table to a
12-column grid. Embedded TrueType fonts support European player names, and
image components can hold separately rendered charts and court diagrams.
Automatic page flow provides an overflow fallback without a browser runtime.

This was validated with a working generator: a five-set match with 27 roster
entries produces one A4 page, with readable PDF text and embedded score plots.
This is a functional validation, not a performance benchmark or proof that
arbitrary rosters fit one page. Fixed row heights need care with long names.

[Maroto's current README](https://github.com/johnfercher/maroto) advertises
v2.4.4, whose [go.mod](https://github.com/johnfercher/maroto/blob/v2.4.4/go.mod)
requires Go 1.26.1. The project now targets Go 1.26.1 and pins Maroto v2.4.4,
which uses `phpdave11/gofpdf`. This replaces the initial v2.3.1 compatibility
pin used with the previously installed Go 1.25.11 toolchain.

Maroto is a document-layout layer, not an analytics or plotting library.
The current generator draws simple score charts with Go's image packages.
Court diagrams can follow the same path. If publication-quality vector plots
become essential, investigate vector drawing support or a separate plotting
pipeline before committing to raster plots throughout.

## When another renderer would fit better

If the requirement becomes close visual reproduction of volleyreport's HTML
templates, use Go `html/template` plus headless Chromium print-to-PDF, driven
by [chromedp](https://github.com/chromedp/chromedp). HTML tables, CSS and SVG
would simplify reproducing those layouts, at the cost of installing and
operating a browser. This is an architectural alternative, not a tested
implementation in this project.

For the requested Go-generated match summary, that runtime cost is unnecessary:
keep Maroto and invest next in rally/rotation statistics and richer charts.

## Validation

Unit tests cover attack efficiency, reception percentages, unknown-player
team totals, score extraction, missing denominators, invalid evaluations,
pre-serve rotations, ace rallies without receptions, sideout and breakpoint
rates, inferred attack phases, phantom set markers, score corrections,
and PDF generation. `go test ./...` and `go vet ./...` are run with the stable
project-specific `/tmp/go-volleyreport-build-cache`.

The generated sample was inspected with `pdfinfo`, `pdftotext`, and a rendered
page preview. Local godvw fixtures were also exercised through the CLI.
The upstream README image was used for visual and selected numerical checks;
full statistical parity remains unverified.
