package volleyreport

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strconv"
	"strings"

	"github.com/johnfercher/go-tree/node"
	"github.com/johnfercher/maroto/v2/pkg/consts/align"
	"github.com/johnfercher/maroto/v2/pkg/consts/extension"
	"github.com/johnfercher/maroto/v2/pkg/consts/fontstyle"
	"github.com/johnfercher/maroto/v2/pkg/core"
	"github.com/johnfercher/maroto/v2/pkg/core/entity"
	"github.com/johnfercher/maroto/v2/pkg/props"
)

type lineupStyle int

const (
	lineupStarter lineupStyle = iota
	lineupSetter
	lineupSubstitute
	lineupLibero
)

type lineupBadge struct {
	label string
	style lineupStyle
}

func playerBadge(p Player, set int) *lineupBadge {
	if set < 1 || set > len(p.Starting) {
		return nil
	}
	i := set - 1
	value := p.Starting[i]
	if value == "" {
		return nil
	}
	if p.Libero {
		return &lineupBadge{"L", lineupLibero}
	}
	if value == "*" || value == "." {
		numbers := make([]string, len(p.SubstitutedFor[i]))
		for j, n := range p.SubstitutedFor[i] {
			numbers[j] = strconv.Itoa(n)
		}
		label := strings.Join(numbers, ",")
		if label == "" {
			label = "."
		}
		return &lineupBadge{label, lineupSubstitute}
	}
	position, err := strconv.Atoi(value)
	if err != nil || position < 1 || position > 6 {
		return nil
	}
	style := lineupStarter
	if p.StartingSetter[i] {
		style = lineupSetter
	}
	return &lineupBadge{value, style}
}

func (b *lineupBadge) SetConfig(_ *entity.Config) {}

func (b *lineupBadge) GetStructure() *node.Node[core.Structure] {
	return node.New(core.Structure{Type: "lineup_badge", Value: b.label})
}

func (b *lineupBadge) GetHeight(_ core.Provider, _ *entity.Cell) float64 { return 3.6 }

func (b *lineupBadge) Render(provider core.Provider, cell *entity.Cell) {
	width := min(cell.Width-0.2, max(3.4, float64(len(b.label))*1.1))
	badgeCell := entity.Cell{X: cell.X + (cell.Width-width)/2, Y: cell.Y + 0.3, Width: width, Height: 4.0}
	background := badgeBackground(b.style)
	provider.AddImageFromBytes(background, &badgeCell, &props.Rect{Percent: 100}, extension.Png)
	textColor := &props.Color{Red: 255, Green: 255, Blue: 255}
	style := fontstyle.Normal
	if b.style == lineupSetter {
		textColor = &props.Color{}
	}
	if b.style == lineupStarter || b.style == lineupSetter {
		style = fontstyle.Bold
	}
	provider.AddText(b.label, &badgeCell, &props.Text{
		Family: "report", Size: min(6.7, width*6/float64(max(len(b.label), 1))),
		Style: style, Align: align.Center, Top: 0.05, Color: textColor,
	})
}

func badgeBackground(style lineupStyle) []byte {
	const width, height, radius = 100, 100, 17
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	fill := color.RGBA{68, 68, 68, 255}
	if style == lineupSetter {
		fill = color.RGBA{255, 255, 255, 255}
	}
	if style == lineupSubstitute || style == lineupLibero {
		fill = color.RGBA{153, 153, 153, 255}
	}
	inside := func(x, y, inset int) bool {
		if x < inset || y < inset || x >= width-inset || y >= height-inset {
			return false
		}
		r := radius - inset
		cx := max(inset+r, min(x, width-inset-r-1))
		cy := max(inset+r, min(y, height-inset-r-1))
		return (x-cx)*(x-cx)+(y-cy)*(y-cy) <= r*r
	}
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			if !inside(x, y, 0) {
				continue
			}
			c := fill
			if (style == lineupSetter || style == lineupSubstitute) && !inside(x, y, 4) {
				c = color.RGBA{0, 0, 0, 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	var buffer bytes.Buffer
	_ = png.Encode(&buffer, img)
	return buffer.Bytes()
}
