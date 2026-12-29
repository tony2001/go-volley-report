package volleyreport

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"math"
	"slices"
	"strconv"

	"github.com/johnfercher/maroto/v2"
	pdfimage "github.com/johnfercher/maroto/v2/pkg/components/image"
	"github.com/johnfercher/maroto/v2/pkg/components/page"
	"github.com/johnfercher/maroto/v2/pkg/components/row"
	"github.com/johnfercher/maroto/v2/pkg/components/text"
	"github.com/johnfercher/maroto/v2/pkg/config"
	"github.com/johnfercher/maroto/v2/pkg/consts/extension"
	"github.com/johnfercher/maroto/v2/pkg/consts/fontstyle"
	"github.com/johnfercher/maroto/v2/pkg/core"
	"github.com/johnfercher/maroto/v2/pkg/fontrepository"
	"github.com/johnfercher/maroto/v2/pkg/props"
)

func writeAnalysisPDF(w io.Writer, summary *Summary, report Report) error {
	if summary == nil {
		return errors.New("nil summary")
	}
	fonts, err := fontrepository.New().
		AddUTF8FontFromBytes("report", fontstyle.Normal, reportFont).
		AddUTF8FontFromBytes("report", fontstyle.Bold, reportBoldFont).Load()
	if err != nil {
		return fmt.Errorf("load report font: %w", err)
	}
	cfg := config.NewBuilder().WithMaxGridSize(reportGridSize).
		WithLeftMargin(10).WithRightMargin(10).WithTopMargin(8).WithBottomMargin(8).
		WithCustomFonts(fonts).WithDefaultFont(&props.Font{Family: "report", Size: 9}).Build()
	m := maroto.New(cfg)
	titles := map[Report]string{ReportRotations: "Rotation report", ReportPlayers: "Player reports", ReportCourt: "Court directions", ReportSetter: "Setter distribution"}
	if report == ReportRotations || report == ReportSetter || report == ReportPlayers && len(summary.Teams[0].Players)+len(summary.Teams[1].Players) == 0 {
		m.AddRows(text.NewAutoRow(titles[report], props.Text{Size: 16, Style: fontstyle.Bold}),
			text.NewAutoRow(summary.Teams[0].Name+" - "+summary.Teams[1].Name), row.New(3))
		m.AddRows(reportScopeRows(summary)...)
	}
	switch report {
	case ReportRotations:
		addRotationRows(m, summary)
	case ReportPlayers:
		if err := addPlayerPages(m, summary); err != nil {
			return err
		}
	case ReportCourt:
		if err := addCourtPages(m, summary); err != nil {
			return err
		}
	case ReportSetter:
		addDistributionRows(m, summary)
	default:
		return fmt.Errorf("unsupported report %q", report)
	}
	doc, err := m.Generate()
	if err != nil {
		return fmt.Errorf("generate %s PDF: %w", report, err)
	}
	data := doc.GetBytes()
	n, err := w.Write(data)
	if err != nil {
		return fmt.Errorf("write PDF: %w", err)
	}
	if n != len(data) {
		return io.ErrShortWrite
	}
	return nil
}

func reportScopeRows(summary *Summary) []core.Row {
	if len(summary.SelectedSets) == 0 {
		return nil
	}
	return []core.Row{text.NewAutoRow(
		fmt.Sprintf("Report scope: sets %v. Match result metadata can include other sets.", summary.SelectedSets),
		props.Text{Size: 8},
	)}
}

func addRotationRows(m core.Maroto, s *Summary) {
	m.AddRows(text.NewAutoRow("SO = points won while receiving. BP = points won while serving. Counts include completed rallies with consecutive scores. P1-P6 identify the team's setter position; ? means unknown.", props.Text{Size: 8}), row.New(3))
	widths := []int{120, 120, 120, 120, 130, 130, 130, 130}
	for team := range s.Teams {
		m.AddRows(text.NewAutoRow(s.Teams[team].Name, props.Text{Style: fontstyle.Bold}),
			tableRow(widths, []string{"Set", "Position", "Won", "Lost", "SO won/recv", "SO%", "BP won/serve", "BP%"}, shadeHeader, 7, 8, fontstyle.Normal))
		found := false
		for i, p := range s.RotationPeriods {
			if p.Team != team {
				continue
			}
			found = true
			v := p.Stats
			m.AddRows(tableRow(widths, []string{
				strconv.Itoa(p.Set), numberOrUnknown(p.Position), strconv.Itoa(v.PointsFor), strconv.Itoa(v.PointsAgainst),
				fmt.Sprintf("%d/%d", v.Sideouts, v.ReceiveRallies), percent(v.Sideouts, v.ReceiveRallies),
				fmt.Sprintf("%d/%d", v.Breakpoints, v.ServeRallies), percent(v.Breakpoints, v.ServeRallies),
			}, alternatingShade(i), 7, 8, fontstyle.Normal))
		}
		if !found {
			m.AddRows(text.NewAutoRow("No completed rally data."))
		}
		m.AddRows(row.New(4))
	}
}

func numberOrUnknown(value int) string {
	if value == 0 {
		return "?"
	}
	return strconv.Itoa(value)
}

func addDistributionRows(m core.Maroto, s *Summary) {
	type contextKey struct {
		team, set, setter, rotation int
		reception                   string
	}
	context := func(g Distribution) contextKey {
		return contextKey{g.Team, g.Set, g.Setter, g.Rotation, g.Reception}
	}
	totals := map[contextKey]int{}
	for _, g := range s.Distribution {
		totals[context(g)] += g.Attempts
	}
	m.AddRows(text.NewAutoRow("Setter attribution requires the immediately preceding contact to be a set by the same team. ? means unknown. Rec is the reception grade on the first attack; - means no reception context. Share is within the same set, setter, rotation and reception context.", props.Text{Size: 8}), row.New(3))
	widths := []int{55, 70, 55, 60, 90, 65, 90, 70, 75, 90, 85, 100, 95}
	for team := range s.Teams {
		m.AddRows(text.NewAutoRow(s.Teams[team].Name, props.Text{Style: fontstyle.Bold}),
			tableRow(widths, []string{"Set", "Setter", "Rot", "Rec", "Attacker", "Zone", "Combo", "Att", "Share", "Kill", "Kill%", "Err/Blk", "Eff%"}, shadeHeader, 7, 7, fontstyle.Normal))
		found := false
		for i, g := range s.Distribution {
			if g.Team != team {
				continue
			}
			found = true
			total := totals[context(g)]
			reception := g.Reception
			if reception == "" {
				reception = "-"
			}
			zone, combo := g.Zone, g.Combination
			if zone == "" {
				zone = "?"
			}
			if combo == "" {
				combo = "?"
			}
			m.AddRows(tableRow(widths, []string{
				strconv.Itoa(g.Set), numberOrUnknown(g.Setter), numberOrUnknown(g.Rotation), reception, numberOrUnknown(g.Attacker), zone, combo,
				strconv.Itoa(g.Attempts), percent(g.Attempts, total), strconv.Itoa(g.Kills), percent(g.Kills, g.Attempts),
				fmt.Sprintf("%d/%d", g.Errors, g.Blocked), percent(g.Kills-g.Errors-g.Blocked, g.Attempts),
			}, alternatingShade(i), 7, 7, fontstyle.Normal))
		}
		if !found {
			m.AddRows(text.NewAutoRow("No attack contacts."))
		}
		m.AddRows(row.New(4))
	}
}

func addCourtPages(m core.Maroto, s *Summary) error {
	for team := range s.Teams {
		for _, skill := range []string{"S", "A"} {
			var contacts []LocatedContact
			for _, c := range s.Locations {
				if c.Team == team && c.Skill == skill {
					contacts = append(contacts, c)
				}
			}
			name := "Serve"
			if skill == "A" {
				name = "Attack"
			}
			plotted := 0
			zones := map[string]int{}
			for _, c := range contacts {
				if c.Start != nil && c.End != nil {
					plotted++
				}
				start, end := knownCode(c.StartZone), knownCode(c.EndZone)
				if start == "" {
					start = "?"
				}
				if end == "" {
					end = "?"
				}
				zones[start+" -> "+end]++
			}
			img, err := courtChart(contacts)
			if err != nil {
				return err
			}
			rows := []core.Row{
				text.NewAutoRow(s.Teams[team].Name+" - "+name, props.Text{Size: 14, Style: fontstyle.Bold}),
				text.NewAutoRow(fmt.Sprintf("%d contacts; %d complete directions; %d without both coordinates.", len(contacts), plotted, len(contacts)-plotted), props.Text{Size: 9}),
			}
			rows = append(rows, courtDirectionLegendRows()...)
			rows = append(rows,
				pdfimage.NewFromBytesRow(130, img, extension.Png),
				tableRow([]int{500, 500}, []string{"Start zone -> end zone", "Contacts"}, shadeHeader, 6, 9, fontstyle.Normal),
			)
			keys := make([]string, 0, len(zones))
			for key := range zones {
				keys = append(keys, key)
			}
			slices.Sort(keys)
			for i, key := range keys {
				rows = append(rows, tableRow([]int{500, 500}, []string{key, strconv.Itoa(zones[key])}, alternatingShade(i), 6, 9, fontstyle.Normal))
			}
			rows = append(reportScopeRows(s), rows...)
			m.AddPages(page.New().Add(rows...))
		}
	}
	return nil
}

func courtDirectionLegendRows() []core.Row {
	columns := make([]core.Col, 0, 7)
	for _, entry := range []struct {
		name, meaning, evaluation string
	}{
		{"Green", "= winner", "#"},
		{"Red", "= error", "="},
		{"Blue", "= other", ""},
	} {
		shade := courtOutcomeColor(entry.evaluation)
		columns = append(columns,
			text.NewCol(70, entry.name, props.Text{Size: 8, Style: fontstyle.Bold, Color: &props.Color{
				Red: int(shade.R), Green: int(shade.G), Blue: int(shade.B),
			}}),
			text.NewCol(130, entry.meaning, props.Text{Size: 8}),
		)
	}
	columns = append(columns, text.NewCol(400, "Circle = start; arrow = end.", props.Text{Size: 8}))
	return []core.Row{
		text.NewAutoRow("Starts face upward. Coordinates rotate 180 degrees when the start is in the upper half.", props.Text{Size: 8}),
		row.New(4).Add(columns...),
	}
}

func courtOutcomeColor(evaluation string) color.RGBA {
	switch evaluation {
	case "#":
		return color.RGBA{25, 140, 80, 255}
	case "=":
		return color.RGBA{195, 50, 50, 255}
	default:
		return color.RGBA{50, 105, 170, 255}
	}
}

func courtChart(contacts []LocatedContact) ([]byte, error) {
	img := image.NewRGBA(image.Rect(0, 0, 320, 580))
	draw.Draw(img, img.Bounds(), &image.Uniform{color.RGBA{248, 250, 252, 255}}, image.Point{}, draw.Src)
	ink := color.RGBA{92, 107, 120, 255}
	line := func(x1, y1, x2, y2 int, c color.RGBA) {
		steps := max(abs(x2-x1), abs(y2-y1), 1)
		for i := 0; i <= steps; i++ {
			x := x1 + (x2-x1)*i/steps
			y := y1 + (y2-y1)*i/steps
			img.Set(x, y, c)
		}
	}
	for _, e := range [][4]int{{52, 74, 268, 74}, {52, 74, 52, 506}, {268, 74, 268, 506}, {52, 506, 268, 506}, {52, 290, 268, 290}, {52, 218, 268, 218}, {52, 362, 268, 362}} {
		line(e[0], e[1], e[2], e[3], ink)
	}
	for _, c := range contacts {
		if c.Start == nil || c.End == nil {
			continue
		}
		start, end := *c.Start, *c.End
		if start.Y > 50 {
			start.X, start.Y = 99-start.X, 100-start.Y
			end.X, end.Y = 99-end.X, 100-end.Y
		}
		sx, sy := courtPixel(start)
		ex, ey := courtPixel(end)
		shade := courtOutcomeColor(c.Evaluation)
		line(sx, sy, ex, ey, shade)
		for i := range 24 {
			angle := float64(i) * math.Pi / 12
			img.Set(sx+int(3*math.Cos(angle)), sy+int(3*math.Sin(angle)), shade)
		}
		angle := math.Atan2(float64(ey-sy), float64(ex-sx))
		for _, offset := range []float64{-0.5, 0.5} {
			line(ex, ey, ex-int(9*math.Cos(angle+offset)), ey-int(9*math.Sin(angle+offset)), shade)
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func courtPixel(point CourtPoint) (x, y int) {
	// DVW grid cells include the space outside the court. The court boundaries
	// lie at X=9.5..89.5 and Y=9.5..90.5; the net lies at Y=50.
	x = 52 + int(math.Round((point.X-9.5)*216/80))
	y = 506 - int(math.Round((point.Y-9.5)*432/81))
	return x, y
}
