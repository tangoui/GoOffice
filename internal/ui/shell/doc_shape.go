package shell

import (
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/paint"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/ui/slidepaint"
)

var wordShapes = i18n.ByLocale(func() []struct{ name, geometry string } {
	return []struct{ name, geometry string }{
		{i18n.T("ribbon.toolbar.rectangle"), "rect"},
		{i18n.T("word.shape.roundedRectangle"), "roundRect"},
		{i18n.T("ribbon.toolbar.oval"), "ellipse"},
		{i18n.T("word.shape.triangle"), "triangle"},
		{i18n.T("word.shape.diamond"), "diamond"},
		{i18n.T("word.shape.rightArrow"), "rightArrow"},
	}
})

func (p wordPainter) drawWordShape(r geom.Rect, shape string) {
	outline := slidepaint.PresetOutline(slidepaint.PresetPath(shape, float64(r.W), float64(r.H), nil))
	p.list.Transform(geom.Translate(r.X, r.Y))
	p.list.Path(outline, wordColor("dbeafe", p.ink))
	p.list.StrokePath(outline, paint.StrokeStyle{Width: 1.2}, wordColor("2b6cf0", p.ink))
	p.list.Pop()
}
