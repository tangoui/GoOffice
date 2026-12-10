package slidepaint

import (
	"image/color"
	"strconv"
	"strings"

	"onepage-office/internal/core/chart"
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/pptx"
	chartview "onepage-office/internal/ui/chart"
	"onepage-office/internal/ui/layout"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/text"
)

func (a painter) table(t *pptx.Table, r geom.Rect) {
	cols := len(t.ColumnWidthsEMU)
	if cols == 0 || len(t.Rows) == 0 {
		return
	}
	widths := make([]float32, cols+1)
	for i, w := range t.ColumnWidthsEMU {
		widths[i+1] = widths[i] + a.px(w)
	}
	heights := make([]float32, len(t.Rows)+1)
	for i, row := range t.Rows {
		heights[i+1] = heights[i] + a.px(row.HeightEMU)
	}
	fit := func(edges []float32, size float32) {
		total := edges[len(edges)-1]
		for i := range edges {
			if total > 0 {
				edges[i] *= size / total
			} else {
				edges[i] = float32(i) * size / float32(len(edges)-1)
			}
		}
	}
	fit(widths, r.W)
	fit(heights, r.H)
	for y, row := range t.Rows {
		for x, cell := range row.Cells[:min(cols, len(row.Cells))] {
			if cell.HMerge || cell.VMerge {
				continue
			}
			right := widths[min(cols, x+max(1, cell.GridSpan))]
			bottom := heights[min(len(t.Rows), y+max(1, cell.RowSpan))]
			bounds := geom.R(r.X+widths[x], r.Y+heights[y], right-widths[x], bottom-heights[y])
			fill := cell.Fill
			if fill.Kind == "" {
				fill = dml.Paint{Kind: "solidFill", Color: dml.Color{Kind: "schemeClr", Value: "accent1", Transforms: "tint=10000"}}
				if t.FirstRow && y == 0 {
					fill.Color.Transforms = ""
				} else if t.Banded && y%2 == 1 {
					fill.Color = dml.Color{Kind: "schemeClr", Value: "bg1"}
				}
			}
			a.c.Transform(geom.Translate(bounds.X, bounds.Y))
			a.fill(nil, geom.R(0, 0, bounds.W, bounds.H), fill)
			a.c.Pop()
			a.c.Stroke(bounds, geom.Rad(0), max(.5, a.scale*.5), hexColor("cbd5e1"))
			a.c.Clip(bounds, geom.Rad(0))
			a.text(cell.Text, bounds)
			a.c.Pop()
		}
	}
}

func (a painter) chart(s *pptx.GraphicFrame, r geom.Rect) {
	if !strings.HasSuffix(s.URI, "/chart") {
		a.placeholder(r, i18n.T("slides.anim.object"))
		return
	}
	var data []byte
	if a.opt.Media != nil {
		data = a.opt.Media.Charts[s.RelID]
	} else {
		data, _ = a.p.ChartData(a.s, s.RelID)
	}
	model, err := chart.Read(data)
	if err != nil || len(model.Series) == 0 {
		a.placeholder(r, i18n.T("ribbon.toolbar.chart"))
		return
	}
	chartview.Draw(a.c, r, model, chartview.Options{
		Scale: a.scale, Unit: a.px(a.p.SlideWEMU) / 100,
		Color: func(index int) color.NRGBA {
			return ResolveColor(dml.Color{Kind: "schemeClr", Value: "accent" + strconv.Itoa(index%6+1)}, a.theme, a.mapping)
		},
		Label: func(value string, pos geom.Point, size float32, ink color.NRGBA) {
			if model.Kind != chart.Bar {
				style, _ := textStyle(layout.FontSpec{}, float64(size), []rune(value))
				shaped := text.Shape(value, style, text.Options{NoWrap: true})
				pos.X -= shaped.Width / 2
			}
			span := TextSpan{Text: value, Origin: pos, Size: size, Color: ink}
			if a.opt.DrawText != nil {
				a.opt.DrawText(a.c, span)
			} else {
				DrawText(a.c, span)
			}
		},
	})
}
