package slidepaint

import (
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"

	"onepage-office/internal/core/ooxml/pptx"
)

func paintInk(target PaintTarget, area geom.Rect, strokes []pptx.InkStroke) {
	for _, stroke := range strokes {
		if len(stroke.Points) == 0 {
			continue
		}
		ink := hexColor(stroke.Color)
		if stroke.Tool == "highlighter" {
			ink.A = 97
		}
		point := func(p pptx.InkPoint) geom.Point {
			return geom.Pt(area.X+float32(p.X)*area.W, area.Y+float32(p.Y)*area.H)
		}
		start := point(stroke.Points[0])
		width := max(.5, float32(stroke.Width)*area.W)
		if len(stroke.Points) == 1 {
			target.Fill(geom.R(start.X-width/2, start.Y-width/2, width, width), geom.Rad(width/2), ink)
			continue
		}
		path := new(paint.Path).MoveTo(start.X, start.Y)
		for _, p := range stroke.Points[1:] {
			pt := point(p)
			path.LineTo(pt.X, pt.Y)
		}
		target.StrokePath(path, paint.StrokeStyle{Width: width, Cap: paint.CapRound}, ink)
	}
}
