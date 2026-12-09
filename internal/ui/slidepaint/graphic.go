package slidepaint

import (
	"image/color"
	"math"
	"slices"
	"strconv"
	"strings"

	"gooffice/internal/core/ooxml/dml"
	"gooffice/internal/core/ooxml/pptx"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"
	"gooffice/internal/core/ooxml/xmlx"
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

type chartSeries struct {
	values []float64
	labels []string
}

func (a painter) chart(s *pptx.GraphicFrame, r geom.Rect) {
	if !strings.HasSuffix(s.URI, "/chart") {
		a.placeholder(r, "对象")
		return
	}
	var data []byte
	if a.opt.Media != nil {
		data = a.opt.Media.Charts[s.RelID]
	} else {
		data, _ = a.p.ChartData(a.s, s.RelID)
	}
	node, err := xmlx.Parse(data)
	if err != nil {
		a.placeholder(r, "图表")
		return
	}
	ns := node.Namespace()
	plot := node.Child(ns, "chart").Child(ns, "plotArea")
	for _, kind := range []string{"barChart", "lineChart", "pieChart", "doughnutChart"} {
		part := plot.Child(ns, kind)
		if part == nil {
			continue
		}
		var series []chartSeries
		for _, ser := range part.Elements(ns, "ser") {
			var item chartSeries
			for _, v := range chartPoints(ser.Child(ns, "val"), ns, "numRef", "numCache", "numLit") {
				n, err := strconv.ParseFloat(v, 64)
				if err != nil || math.IsInf(n, 0) || math.IsNaN(n) {
					n = 0
				}
				item.values = append(item.values, n)
			}
			item.labels = chartPoints(ser.Child(ns, "cat"), ns, "strRef", "strCache", "strLit")
			if len(item.values) > 0 {
				series = append(series, item)
			}
		}
		if len(series) == 0 {
			break
		}
		if kind == "pieChart" || kind == "doughnutChart" {
			a.pie(series[0].values, r, kind == "doughnutChart")
		} else {
			a.xyChart(series, r, kind == "lineChart")
		}
		return
	}
	a.placeholder(r, "图表")
}

func chartPoints(parent *xmlx.Node, ns, ref, cache, lit string) []string {
	n := parent.Child(ns, lit)
	if n == nil {
		n = parent.Child(ns, ref).Child(ns, cache)
	}
	points := n.Elements(ns, "pt")
	slices.SortFunc(points, func(a, b *xmlx.Node) int { return a.Int("", "idx") - b.Int("", "idx") })
	var out []string
	for _, p := range points {
		out = append(out, p.Child(ns, "v").Content())
	}
	return out
}
func (a painter) seriesColor(index int) color.NRGBA {
	return ResolveColor(dml.Color{Kind: "schemeClr", Value: "accent" + strconv.Itoa(index%6+1)}, a.theme, a.mapping)
}
func (a painter) pie(vals []float64, r geom.Rect, hole bool) {
	var total float64
	for _, v := range vals {
		total += max(0, v)
	}
	if total <= 0 {
		return
	}
	rad := min(r.W, r.H) * .42
	cx, cy := r.W/2, r.H/2
	start := -math.Pi / 2
	for i, v := range vals {
		if v <= 0 {
			continue
		}
		sweep := max(0, v) / total * 2 * math.Pi
		x, y := cx+rad*float32(math.Cos(start)), cy+rad*float32(math.Sin(start))
		ops := arcOps(float64(x), float64(y), float64(rad), float64(rad), start, sweep, 1, 1)
		path := paint.NewPath().MoveTo(cx, cy).LineTo(x, y).Append(tangoPath(ops)).Close()
		a.c.Path(path, a.seriesColor(i))
		start += sweep
	}
	if hole {
		a.c.Path(paint.NewPath().Circle(cx, cy, rad/2), color.NRGBA{255, 255, 255, 255})
	}
}
func (a painter) xyChart(series []chartSeries, r geom.Rect, lines bool) {
	var maxVal, minVal float64
	var count int
	for _, s := range series {
		count = max(count, len(s.values))
		for _, v := range s.values {
			maxVal = max(maxVal, v)
			minVal = min(minVal, v)
		}
	}
	if maxVal == minVal {
		maxVal = 1
	}
	bounds := geom.R(r.X+r.W*.045, r.Y+r.H*.06, r.W*.91, r.H*.81)
	width := bounds.W / float32(count)
	valueY := func(v float64) float32 { return bounds.Y + bounds.H*(1-float32((v-minVal)/(maxVal-minVal))) }
	base := valueY(0)
	a.c.Fill(geom.R(bounds.X, base, bounds.W, max(1, a.scale)), geom.Rad(0), hexColor("cbd5e1"))
	for j, s := range series {
		col := a.seriesColor(j)
		path := paint.NewPath()
		for i, v := range s.values {
			x := bounds.X + width*(float32(i)+.5)
			y := valueY(v)
			if lines {
				if i == 0 {
					path.MoveTo(x, y)
				} else {
					path.LineTo(x, y)
				}
				a.c.Path(paint.NewPath().Circle(x, y, max(2, a.scale*3)), col)
			} else {
				w := width * .71 / float32(len(series))
				bar := geom.R(x-width*.355+float32(j)*w, min(y, base), w*.93, max(1, float32(math.Abs(float64(y-base)))))
				top := color.NRGBA{R: uint8(float32(col.R)*.7 + 76.5), G: uint8(float32(col.G)*.7 + 76.5), B: uint8(float32(col.B)*.7 + 76.5), A: col.A}
				a.c.LinearStops(bar, geom.Rad(2), geom.Pt(bar.X, bar.Y), geom.Pt(bar.X, bar.Y+bar.H), paint.Stop{Offset: 0, Color: top}, paint.Stop{Offset: 1, Color: col})
				if bounds.W > 65 && len(series) == 1 {
					value := strconv.FormatFloat(v, 'f', -1, 64)
					size := min(width*.18, r.H*.065)
					DrawText(a.c, TextSpan{Text: value, Origin: geom.Pt(x-size*float32(len(value))*.27, y-size*.35), Size: size, Color: hexColor("334155")})
				}
			}
			if j == 0 && i < len(s.labels) && bounds.W > 60 {
				size := min(width*.18, r.H*.06)
				if size > 1 {
					DrawText(a.c, TextSpan{Text: s.labels[i], Origin: geom.Pt(x-width*.29, bounds.Y+bounds.H+size*1.12), Size: size, Color: hexColor("64748b")})
				}
			}
		}
		if lines {
			a.c.StrokePath(path, paint.StrokeStyle{Width: max(1, a.scale*1.5)}, col)
		}
	}
}
