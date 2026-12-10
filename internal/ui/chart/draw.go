// Package chart draws charts into a Tango display list.
package chart

import (
	"image/color"
	"math"
	"strconv"

	"onepage-office/internal/core/chart"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"
)

type Target interface {
	Fill(geom.Rect, geom.Radii, color.NRGBA)
	LinearStops(geom.Rect, geom.Radii, geom.Point, geom.Point, ...paint.Stop)
	Path(*paint.Path, color.NRGBA)
	StrokePath(*paint.Path, paint.StrokeStyle, color.NRGBA)
}

type Options struct {
	Scale float32
	Unit  float32
	Color func(index int) color.NRGBA
	Label func(string, geom.Point, float32, color.NRGBA)
}

var palette = [...]color.NRGBA{
	{0x5d, 0x87, 0xff, 255}, {0x4a, 0xb8, 0x84, 255}, {0xf1, 0x92, 0x51, 255},
	{0x8e, 0x72, 0xdf, 255}, {0x42, 0xb9, 0xd3, 255}, {0xde, 0x64, 0x73, 255},
}

func Draw(target Target, bounds geom.Rect, model chart.Model, opt Options) {
	if len(model.Series) == 0 || bounds.W <= 0 || bounds.H <= 0 {
		return
	}
	if opt.Color == nil {
		opt.Color = func(i int) color.NRGBA { return palette[i%len(palette)] }
	}
	if opt.Label == nil {
		opt.Label = func(string, geom.Point, float32, color.NRGBA) {}
	}
	switch model.Kind {
	case chart.Pie, chart.Doughnut:
		drawPie(target, bounds, model, opt)
	case chart.Line, chart.Column, chart.Bar:
		drawAxes(target, bounds, model, opt)
	}
}

func drawPie(target Target, bounds geom.Rect, model chart.Model, opt Options) {
	values := model.Series[0].Values
	var largest float64
	for _, value := range values {
		largest = max(largest, value)
	}
	if largest <= 0 {
		return
	}
	var total float64
	for _, value := range values {
		total += max(0, value/largest)
	}
	radius := min(bounds.W, bounds.H) * .42
	cx, cy := bounds.X+bounds.W/2, bounds.Y+bounds.H/2
	start := -math.Pi / 2
	for index, value := range values {
		if value <= 0 {
			continue
		}
		sweep := (value / largest) / total * 2 * math.Pi
		part := paint.NewPath().MoveTo(cx, cy).Arc(cx, cy, radius, start, sweep).Close()
		target.Path(part, opt.Color(index))
		start += sweep
	}
	if model.Kind == chart.Doughnut {
		target.Path(paint.NewPath().Circle(cx, cy, radius/2), color.NRGBA{255, 255, 255, 255})
	}
}

func drawAxes(target Target, rect geom.Rect, model chart.Model, opt Options) {
	var high, low float64
	var count int
	for _, series := range model.Series {
		count = max(count, len(series.Values))
		for _, value := range series.Values {
			high = max(high, value)
			low = min(low, value)
		}
	}
	if count == 0 {
		return
	}
	if high == low {
		high = 1
	}
	axisInk := color.NRGBA{0xcb, 0xd5, 0xe1, 255}
	valueInk := color.NRGBA{0x33, 0x41, 0x55, 255}
	categoryInk := color.NRGBA{0x64, 0x74, 0x8b, 255}
	bounds := geom.R(rect.X+rect.W*.045, rect.Y+rect.H*.06, rect.W*.91, rect.H*.81)
	unit := opt.Unit
	if unit <= 0 {
		unit = rect.W / 70
	}
	if model.Kind == chart.Column && low == 0 {
		plotHeight := max(1, rect.H-unit*3.2)
		bounds = geom.R(rect.X+rect.W*.03, rect.Y+plotHeight*.14, rect.W*.94, plotHeight*.86)
	}
	horizontal := model.Kind == chart.Bar
	if horizontal {
		bounds.X += bounds.W * .2
		bounds.W *= .8
	}
	width := bounds.W / float32(count)
	if horizontal {
		width = bounds.H / float32(count)
	}
	valuePoint := func(value float64) float32 {
		scale := max(high, -low)
		ratio := float32((value/scale - low/scale) / (high/scale - low/scale))
		if horizontal {
			return bounds.X + bounds.W*ratio
		}
		return bounds.Y + bounds.H*(1-ratio)
	}
	base := valuePoint(0)
	baseline := geom.R(bounds.X, base, bounds.W, max(1, opt.Scale))
	if horizontal {
		baseline = geom.R(base, bounds.Y, max(1, opt.Scale), bounds.H)
	}
	target.Fill(baseline, geom.Rad(0), axisInk)
	for j, series := range model.Series {
		col := opt.Color(j)
		path := paint.NewPath()
		for i, value := range series.Values {
			x := bounds.X + width*(float32(i)+.5)
			y := valuePoint(value)
			if horizontal {
				x, y = y, bounds.Y+width*(float32(i)+.5)
			}
			if model.Kind == chart.Line {
				if i == 0 {
					path.MoveTo(x, y)
				} else {
					path.LineTo(x, y)
				}
				target.Path(paint.NewPath().Circle(x, y, max(2, opt.Scale*3)), col)
			} else {
				cluster := width * .71
				if !horizontal && low == 0 {
					gap := min(width*.6, rect.W*.04)
					cluster = width - gap*float32(count-1)/float32(count)
					x = bounds.X + cluster/2 + float32(i)*(cluster+gap)
				}
				group := cluster / float32(len(model.Series))
				offset := -cluster/2 + float32(j)*group
				bar := geom.R(x+offset, min(y, base), group*.93, max(1, abs(y-base)))
				if horizontal {
					bar = geom.R(min(x, base), y+offset, max(1, abs(x-base)), group*.93)
				}
				light := color.NRGBA{R: uint8(float32(col.R)*.7 + 76.5), G: uint8(float32(col.G)*.7 + 76.5), B: uint8(float32(col.B)*.7 + 76.5), A: col.A}
				radius := min(.6*unit, bar.H/2, bar.W/2)
				target.LinearStops(bar, geom.Radii{TL: radius, TR: radius}, geom.Pt(bar.X, bar.Y), geom.Pt(bar.X, bar.Y+bar.H), paint.Stop{Offset: 0, Color: light}, paint.Stop{Offset: 1, Color: col})
				if !horizontal && bounds.W > 65 && len(model.Series) == 1 {
					label := strconv.FormatFloat(value, 'f', -1, 64)
					size := min(width*.18, 1.6*unit)
					labelY := y - size*.35
					if value < 0 {
						labelY = y - size*.12
					}
					opt.Label(label, geom.Pt(x, labelY), size, valueInk)
				}
			}
			if j == 0 && i < len(series.Categories) && bounds.W > 60 {
				size := min(width*.18, 1.5*unit)
				if size > 1 {
					pos := geom.Pt(x, bounds.Y+bounds.H+size*1.8)
					if horizontal {
						pos = geom.Pt(rect.X+3, y+size*.35)
					}
					opt.Label(series.Categories[i], pos, size, categoryInk)
				}
			}
		}
		if model.Kind == chart.Line {
			target.StrokePath(path, paint.StrokeStyle{Width: max(1, opt.Scale*1.5)}, col)
		}
	}
}

func abs(v float32) float32 { return max(v, -v) }
