package layout

import (
	"image/color"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"
	"github.com/tangoui/tango/ui/text"

	"onepage-office/internal/core/diagram"
)

func PaintDiagram(l *paint.List, scene diagram.Scene, area geom.Rect, scale float32, selected, connecting int) {
	point := func(p diagram.Point) geom.Point {
		return geom.Pt(area.X+float32(p.X-scene.Bounds.X)*scale, area.Y+float32(p.Y-scene.Bounds.Y)*scale)
	}
	polygon := func(points []diagram.Point) *paint.Path {
		path := paint.NewPath()
		p := point(points[0])
		path.MoveTo(p.X, p.Y)
		for _, pt := range points[1:] {
			p = point(pt)
			path.LineTo(p.X, p.Y)
		}
		return path.Close()
	}
	stroke := color.NRGBA{R: 93, G: 120, B: 188, A: 255}
	fill := color.NRGBA{R: 238, G: 242, B: 255, A: 255}
	if scene.Type == diagram.Mind {
		fill = color.NRGBA{R: 238, G: 248, B: 242, A: 255}
	}
	ink := color.NRGBA{R: 29, G: 33, B: 41, A: 255}
	l.Fill(area, geom.Rad(0), color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	for _, path := range scene.Edges {
		for i := 1; i < len(path); i++ {
			l.Line(point(path[i-1]), point(path[i]), 2*scale, stroke)
		}
		if scene.Type == diagram.Flow {
			arrow := diagram.Arrow(path)
			l.Path(polygon(arrow[:]), stroke)
		}
	}
	for _, n := range scene.Nodes {
		position := point(diagram.Point{X: n.Bounds.X, Y: n.Bounds.Y})
		r := geom.R(position.X, position.Y, float32(n.Bounds.W)*scale, float32(n.Bounds.H)*scale)
		edge, width := stroke, scale
		if n.ID == selected {
			edge, width = color.NRGBA{R: 43, G: 108, B: 240, A: 255}, 2*scale
		}
		if n.ID == connecting {
			edge, width = color.NRGBA{R: 25, G: 157, B: 85, A: 255}, 2*scale
		}
		if points := diagram.Outline(n.Shape, n.Bounds); len(points) > 0 {
			path := polygon(points)
			l.Path(path, fill)
			l.StrokePath(path, paint.StrokeStyle{Width: width}, edge)
		} else {
			radius := 5 * scale
			if n.Shape == diagram.Terminator {
				radius = r.H / 2
			}
			l.Fill(r, geom.Rad(radius), fill)
			l.Stroke(r, geom.Rad(radius), width, edge)
		}
		labelWidth := r.W - 28*scale
		if n.Shape == diagram.Decision {
			labelWidth = r.W * .54
		}
		shaped := text.Shape(n.Label, text.Style{Size: 13 * scale}, text.Options{MaxWidth: labelWidth, MaxLines: 1, Ellipsis: true})
		l.Glyphs(geom.Pt(r.X+(r.W-shaped.Width)/2, r.Y+(r.H-shaped.Height)/2), shaped.Glyphs, ink)
	}
}
