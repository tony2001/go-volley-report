package volleyreport

import (
	"bytes"
	"cmp"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"slices"
	"strconv"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

const (
	chartImageWidth       = 1900
	chartImageHeight      = 480
	chartPlotLeft         = 90
	chartPlotRightPadding = 10
)

type chartMark struct {
	point image.Point
	team  int
	kind  string
}

func scoreChart(s *Summary) ([]byte, error) {
	return scoreChartWithWidth(s, 1)
}

func scoreChartWithWidth(s *Summary, widthRatio float64) ([]byte, error) {
	const top, bottom, zero = 25, 435, 235
	widthRatio = max(0.01, min(1.0, widthRatio))
	fullRight := chartImageWidth - chartPlotRightPadding
	right := chartPlotLeft + int(float64(fullRight-chartPlotLeft)*widthRatio)
	img := image.NewRGBA(image.Rect(0, 0, chartImageWidth, chartImageHeight))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	parsed, err := opentype.Parse(reportFont)
	if err != nil {
		return nil, fmt.Errorf("parse embedded chart font: %w", err)
	}
	face, err := opentype.NewFace(parsed, &opentype.FaceOptions{Size: 16, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		return nil, fmt.Errorf("create chart font face: %w", err)
	}
	label := func(x, y int, value string) {
		d := font.Drawer{Dst: img, Src: image.NewUniform(color.RGBA{35, 35, 35, 255}), Face: face, Dot: fixed.P(x, y)}
		d.DrawString(value)
	}
	metricLine := func(x, y int, first, second string, firstColor, secondColor color.RGBA) {
		d := font.Drawer{Dst: img, Src: image.NewUniform(firstColor), Face: face, Dot: fixed.P(x, y)}
		d.DrawString(first + "   ")
		d.Src = image.NewUniform(secondColor)
		d.DrawString(second)
	}
	maximum := 4
	for _, score := range s.Scores {
		maximum = max(maximum, abs(score.Home-score.Away))
	}
	maximum = ((maximum + 3) / 4) * 4
	scale := 150 / float64(maximum)
	for tick := -maximum; tick <= maximum; tick += 4 {
		y := zero - int(float64(tick)*scale)
		drawLine(img, chartPlotLeft, y, right, y, color.RGBA{225, 225, 225, 255})
		label(57, y+5, strconv.Itoa(tick))
	}
	label(2, 18, "Home lead")
	label(2, chartImageHeight-5, "Away lead")
	groups := map[int][]Score{}
	for _, score := range s.Scores {
		groups[score.Set] = append(groups[score.Set], score)
	}
	x := chartPlotLeft
	span := right - chartPlotLeft
	marks := []chartMark{}
	for _, set := range s.Sets {
		points := groups[set.Number]
		if len(points) == 0 {
			continue
		}
		setWidth := span * len(points) / max(len(s.Scores), 1)
		drawLine(img, x, top, x, bottom, color.RGBA{150, 150, 150, 255})
		for i, p := range points {
			xa := x + i*setWidth/len(points)
			xb := x + (i+1)*setWidth/len(points)
			y := zero - int(float64(p.Home-p.Away)*scale)
			r := image.Rect(xa, min(y, zero), max(xa+1, xb), max(y, zero)+1)
			draw.Draw(img, r, image.NewUniform(color.RGBA{145, 165, 176, 255}), image.Point{}, draw.Src)
		}
		for _, event := range s.ChartEvents {
			if event.Set != set.Number || event.AfterPoint < 0 || event.AfterPoint >= len(points) {
				continue
			}
			index := event.AfterPoint
			diff := points[index].Home - points[index].Away
			low, high := min(0, diff), max(0, diff)
			for _, neighbor := range []int{index - 1, index + 1} {
				if neighbor >= 0 && neighbor < len(points) {
					d := points[neighbor].Home - points[neighbor].Away
					low, high = min(low, d), max(high, d)
				}
			}
			markX := x + index*setWidth/len(points)
			marks = append(marks, chartMark{
				point: image.Pt(markX, scoreMarkY(event.Team, low, high, scale, zero)),
				team:  event.Team, kind: event.Kind,
			})
		}
		label(x+4, chartImageHeight-20, fmt.Sprintf("Set %d", set.Number))
		// Per-set annotations provide context above and below the score-difference area.
		for team := range 2 {
			p := s.Teams[team].Sets[set.Number]
			if p == nil {
				continue
			}
			y := 45
			if team == 1 {
				y = chartImageHeight - 110
			}
			metricLine(x+6, y, fmt.Sprintf("BP %d/%d", p.Breakpoints, p.ServeRallies), fmt.Sprintf("SO %d/%d", p.Sideouts, p.ReceiveRallies),
				performanceColor(p.Breakpoints, p.ServeRallies, 0, 0.4, 0.6), performanceColor(p.Sideouts, p.ReceiveRallies, 0, 0.4, 0.6))
			metricLine(x+6, y+20, fmt.Sprintf("Att %d/%d", p.Attack.Winners, p.Attack.Total), fmt.Sprintf("Ace %d/%d", p.Serve.Winners, p.Serve.Total),
				performanceColor(p.Attack.Winners, p.Attack.Total, 0, 0.3, 0.6), performanceColor(p.Serve.Winners, p.Serve.Total, 1, 0.4, 0.3))
			blockOpportunities := 0
			if opponent := s.Teams[1-team].Sets[set.Number]; opponent != nil {
				blockOpportunities = opponent.Attack.Total - opponent.Attack.Errors
			}
			metricLine(x+6, y+40, fmt.Sprintf("Blk %d/%d", p.Block.Winners, blockOpportunities), fmt.Sprintf("Err %d", p.ChartErrors),
				performanceColor(p.Block.Winners, blockOpportunities, 1, 0.4, 0.25), performanceColor(p.ChartErrors, p.ErrorOpportunities, -1, 0.4, 0.35))
		}
		for _, timeout := range s.Timeouts {
			if timeout.Set != set.Number {
				continue
			}
			index := max(0, min(timeout.AfterPoint, len(points)))
			diff := timeout.Home - timeout.Away
			// Keep markers outside the filled area and adjacent score steps.
			low, high := min(0, diff), max(0, diff)
			for _, j := range []int{index - 1, index} {
				if j >= 0 && j < len(points) {
					d := points[j].Home - points[j].Away
					low, high = min(low, d), max(high, d)
				}
			}
			marks = append(marks, chartMark{
				point: image.Pt(x+index*setWidth/len(points), scoreMarkY(timeout.Team, low, high, scale, zero)),
				team:  timeout.Team, kind: "timeout",
			})
		}
		x += setWidth
	}
	drawLine(img, chartPlotLeft, zero, right, zero, color.RGBA{70, 70, 70, 255})
	for _, mark := range placeChartMarks(marks, chartPlotLeft, right, top, bottom) {
		drawChartMark(img, mark.point.X, mark.point.Y, mark.kind)
	}
	if len(s.ChartEvents)+len(s.Timeouts) > 0 {
		legend := []struct{ kind, text string }{
			{"timeout", "Timeout"}, {"ace", "Ace"}, {"error", "Error"}, {"block", "Block kill"},
		}
		if right-chartPlotLeft >= 400 {
			legendX := right - 370
			for _, entry := range legend {
				drawChartMark(img, legendX, 14, entry.kind)
				label(legendX+13, 19, entry.text)
				legendX += 13 + len(entry.text)*8 + 17
			}
		}
	}
	if err := face.Close(); err != nil {
		return nil, fmt.Errorf("close chart font face: %w", err)
	}
	var buffer bytes.Buffer
	err = png.Encode(&buffer, img)
	if err != nil {
		return nil, fmt.Errorf("encode score chart: %w", err)
	}
	return buffer.Bytes(), nil
}

func scoreMarkY(team, low, high int, scale float64, zero int) int {
	if team == 1 {
		return zero - int(float64(low)*scale) + 16
	}
	return zero - int(float64(high)*scale) - 16
}

func chartMarkPriority(kind string) int {
	switch kind {
	case "timeout":
		return 0
	case "ace":
		return 1
	case "error":
		return 2
	default:
		return 3
	}
}

func placeChartMarks(marks []chartMark, left, right, top, bottom int) []chartMark {
	slices.SortStableFunc(marks, func(a, b chartMark) int {
		return cmp.Compare(chartMarkPriority(a.kind), chartMarkPriority(b.kind))
	})
	placed := make([]chartMark, 0, len(marks))
	for _, mark := range marks {
		direction := -1
		if mark.team == 1 {
			direction = 1
		}
		found := false
		for vertical := 0; vertical <= bottom-top && !found; vertical += 20 {
			y := mark.point.Y + direction*vertical
			if y < top+9 || y > bottom-9 {
				continue
			}
			for horizontal := 0; horizontal <= right-left && !found; horizontal += 20 {
				xOffsets := []int{0}
				if horizontal > 0 {
					xOffsets = []int{-horizontal, horizontal}
				}
				for _, dx := range xOffsets {
					x := mark.point.X + dx
					if x < left+9 || x > right-9 || chartMarkCollision(x, y, placed) {
						continue
					}
					mark.point = image.Pt(x, y)
					found = true
					break
				}
			}
		}
		if !found {
			mark.point.X = max(left+9, min(right-9, mark.point.X))
			mark.point.Y = max(top+9, min(bottom-9, mark.point.Y))
		}
		placed = append(placed, mark)
	}
	return placed
}

func chartMarkCollision(x, y int, placed []chartMark) bool {
	for _, mark := range placed {
		if abs(mark.point.X-x) < 20 && abs(mark.point.Y-y) < 20 {
			return true
		}
	}
	return false
}

func drawChartMark(img *image.RGBA, x, y int, kind string) {
	if kind == "timeout" {
		drawTimeoutClock(img, x, y, 9)
		return
	}
	drawScoreMark(img, x, y, kind)
}

func drawScoreMark(img *image.RGBA, x, y int, kind string) {
	green := color.RGBA{0, 128, 0, 255}
	white := color.RGBA{255, 255, 255, 255}
	background := green
	if kind == "error" {
		background = color.RGBA{128, 0, 0, 255}
	}
	for dy := -9; dy <= 9; dy++ {
		for dx := -9; dx <= 9; dx++ {
			if dx*dx+dy*dy <= 81 {
				img.SetRGBA(x+dx, y+dy, background)
			}
		}
	}
	switch kind {
	case "ace":
		bolt := [][2]int{{-2, -6}, {2, -1}, {0, -1}, {3, 6}, {-3, 0}, {-1, 0}, {-2, -6}}
		for i := 1; i < len(bolt); i++ {
			drawThickLine(img, x+bolt[i-1][0], y+bolt[i-1][1], x+bolt[i][0], y+bolt[i][1], white)
		}
	case "block":
		for _, finger := range []int{-4, -1, 2, 5} {
			drawThickLine(img, x+finger, y-6, x+finger, y+2, white)
		}
		drawThickLine(img, x-4, y+2, x+4, y+2, white)
		drawThickLine(img, x-3, y+3, x-2, y+6, white)
		drawThickLine(img, x-2, y+6, x+4, y+6, white)
		drawThickLine(img, x+4, y+6, x+5, y+3, white)
	case "error":
		drawThickLine(img, x-4, y-4, x+4, y+4, white)
		drawThickLine(img, x+4, y-4, x-4, y+4, white)
	default:
		// Unknown marks have no symbol.
	}
}

func drawThickLine(img *image.RGBA, x0, y0, x1, y1 int, c color.Color) {
	drawLine(img, x0, y0, x1, y1, c)
	drawLine(img, x0+1, y0, x1+1, y1, c)
}

func drawTimeoutClock(img *image.RGBA, x, y, radius int) {
	for dy := -radius; dy <= radius; dy++ {
		for dx := -radius; dx <= radius; dx++ {
			if dx*dx+dy*dy <= radius*radius {
				img.SetRGBA(x+dx, y+dy, color.RGBA{112, 112, 112, 255})
			}
		}
	}
	for offset := range 2 {
		drawLine(img, x+offset, y, x+offset, y-radius*2/3, color.White)
		drawLine(img, x, y+offset, x+radius/2, y+radius/3+offset, color.White)
	}
}

func drawLine(img *image.RGBA, x0, y0, x1, y1 int, c color.Color) {
	dx, dy := x1-x0, y1-y0
	steps := max(abs(dx), abs(dy), 1)
	for i := 0; i <= steps; i++ {
		img.Set(x0+dx*i/steps, y0+dy*i/steps, c)
	}
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
