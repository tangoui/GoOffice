package shell

import (
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"

	"gooffice/internal/ui/slidepaint"
)

var wordShapes = []struct{ name, geometry string }{
	{"矩形", "rect"},
	{"圆角矩形", "roundRect"},
	{"椭圆", "ellipse"},
	{"三角形", "triangle"},
	{"菱形", "diamond"},
	{"向右箭头", "rightArrow"},
}

func (p wordPainter) drawWordShape(r geom.Rect, shape string) {
	outline := slidepaint.PresetOutline(slidepaint.PresetPath(shape, float64(r.W), float64(r.H), nil))
	p.list.Transform(geom.Translate(r.X, r.Y))
	p.list.Path(outline, wordColor("dbeafe", p.ink))
	p.list.StrokePath(outline, paint.StrokeStyle{Width: 1.2}, wordColor("2b6cf0", p.ink))
	p.list.Pop()
}
