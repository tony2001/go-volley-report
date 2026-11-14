package volleyreport

import (
	"github.com/johnfercher/go-tree/node"
	"github.com/johnfercher/maroto/v2/pkg/consts/linestyle"
	"github.com/johnfercher/maroto/v2/pkg/consts/orientation"
	"github.com/johnfercher/maroto/v2/pkg/core"
	"github.com/johnfercher/maroto/v2/pkg/core/entity"
	"github.com/johnfercher/maroto/v2/pkg/props"
)

// tableBorder redraws the frame after the header's row backgrounds.
type tableBorder struct{}

func (*tableBorder) SetConfig(_ *entity.Config) {}

func (*tableBorder) GetStructure() *node.Node[core.Structure] {
	return node.New(core.Structure{Type: "table_border"})
}

func (*tableBorder) GetHeight(_ core.Provider, _ *entity.Cell) float64 { return 0 }

func (*tableBorder) Render(provider core.Provider, cell *entity.Cell) {
	for _, direction := range []orientation.Type{orientation.Horizontal, orientation.Vertical} {
		for _, offset := range []float64{0, 100} {
			provider.AddLine(cell, &props.Line{
				Color: &props.Color{}, Thickness: 0.2, Orientation: direction, Style: linestyle.Solid,
				OffsetPercent: offset, SizePercent: 100,
			})
		}
	}
}
