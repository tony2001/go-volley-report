package volleyreport

import (
	"strings"
	"sync"
	"unicode"

	"github.com/johnfercher/go-tree/node"
	"github.com/johnfercher/maroto/v2/pkg/components/col"
	"github.com/johnfercher/maroto/v2/pkg/components/row"
	"github.com/johnfercher/maroto/v2/pkg/consts/align"
	"github.com/johnfercher/maroto/v2/pkg/consts/breakline"
	"github.com/johnfercher/maroto/v2/pkg/consts/fontstyle"
	"github.com/johnfercher/maroto/v2/pkg/core"
	"github.com/johnfercher/maroto/v2/pkg/core/entity"
	"github.com/johnfercher/maroto/v2/pkg/props"
	"golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

var semanticFonts = sync.OnceValue(func() [2]*sfnt.Font {
	normal, _ := sfnt.Parse(reportFont)
	bold, _ := sfnt.Parse(reportBoldFont)
	return [2]*sfnt.Font{normal, bold}
})

func semanticWordColor(word string) *props.Color {
	switch strings.ToLower(strings.TrimFunc(word, func(r rune) bool { return !unicode.IsLetter(r) })) {
	case "good":
		return &props.Color{Red: 28, Green: 112, Blue: 62}
	case "risk":
		return &props.Color{Red: 176, Green: 35, Blue: 35}
	default:
		return nil
	}
}

// semanticText colours individual words while retaining inline wrapping.
type semanticText struct {
	value string
	prop  props.Text
}

func semanticTextRow(value string, prop props.Text) core.Row {
	return row.New().Add(col.New(reportGridSize).Add(&semanticText{value: value, prop: prop}))
}

func (t *semanticText) SetConfig(config *entity.Config) { t.prop.MakeValid(config.DefaultFont) }
func (t *semanticText) GetStructure() *node.Node[core.Structure] {
	return node.New(core.Structure{Type: "semantic_text", Value: t.value})
}

func (t *semanticText) width(value string) float64 {
	fonts := semanticFonts()
	f := fonts[0]
	if t.prop.Style == fontstyle.Bold {
		f = fonts[1]
	}
	var buffer sfnt.Buffer
	var advance fixed.Int26_6
	for _, r := range value {
		glyph, _ := f.GlyphIndex(&buffer, r)
		width, _ := f.GlyphAdvance(&buffer, glyph, fixed.I(int(f.UnitsPerEm())), font.HintingNone)
		advance += width
	}
	return float64(advance) / 64 / float64(f.UnitsPerEm()) * t.prop.Size * 25.4 / 72
}

type semanticWord struct {
	value       string
	x, y, width float64
}

func (t *semanticText) layout(provider core.Provider, cell *entity.Cell) ([]semanticWord, float64) {
	lineHeight := provider.GetFontHeight(&props.Font{Family: t.prop.Family, Size: t.prop.Size, Style: t.prop.Style}) * 1.15
	width := cell.Width - t.prop.Left - t.prop.Right
	x, y := 0.0, 0.0
	var words []semanticWord
	spaceWidth := t.width(" ")
	for _, word := range strings.Fields(t.value) {
		w := t.width(word)
		if x > 0 && x+w > width {
			x = 0
			y += lineHeight
		}
		words = append(words, semanticWord{word, x, y, w})
		x += w + spaceWidth
	}
	return words, y + lineHeight + t.prop.Top + t.prop.Bottom
}

func (t *semanticText) GetHeight(provider core.Provider, cell *entity.Cell) float64 {
	_, height := t.layout(provider, cell)
	return height
}

func (t *semanticText) Render(provider core.Provider, cell *entity.Cell) {
	words, _ := t.layout(provider, cell)
	for _, word := range words {
		prop := t.prop
		prop.Left, prop.Right, prop.Top, prop.Bottom = 0, 0, 0, 0
		prop.Align, prop.BreakLineStrategy = align.Left, breakline.EmptySpaceStrategy
		if color := semanticWordColor(word.value); color != nil {
			prop.Color = color
		}
		part := entity.Cell{X: cell.X + t.prop.Left + word.x, Y: cell.Y + t.prop.Top + word.y, Width: word.width + .2, Height: cell.Height}
		provider.AddText(word.value, &part, &prop)
	}
}
