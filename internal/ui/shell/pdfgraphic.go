package shell

import (
	"context"
	"image/color"

	"github.com/tangoui/tango/ui"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/widget"
)

func (s *Shell) armPDFGraphic(v *pdfDocument, graphic engine.Graphic) {
	v.advanced.editing = false
	v.graphic = graphic
	s.setPDFTool(v, "graphic")
}

func (s *Shell) registerPDFGraphic(add func(command.Command)) {
	add(command.Command{ID: "pd:graphic:path", Label: i18n.T("pdf.dropdown.path"), Enabled: s.pdfEditable, Run: func(string) {
		s.armPDFGraphic(s.activePDF(), engine.Graphic{Shape: "line", Width: 2, Color: pdfInkColors[4]})
	}})
}

func (s *Shell) pdfPathMenu(v *pdfDocument) []widget.MenuItem {
	items := make([]widget.MenuItem, 0, 4)
	for _, shape := range []struct{ key, name, icon string }{
		{"pdf.side.line", "line", "line"},
		{"ribbon.toolbar.rectangle", "rect", "shape"},
		{"pdf.dropdown.roundRect", "roundRect", "shape"},
		{"ribbon.toolbar.oval", "ellipse", "shape"},
	} {
		items = append(items, widget.MenuItem{Label: i18n.T(shape.key), Icon: shape.icon, Run: func() {
			s.armPDFGraphic(v, engine.Graphic{Shape: shape.name, Width: 2, Color: pdfInkColors[4]})
		}})
	}
	return items
}

func (s *Shell) pdfCorrectionMenu(c *ui.Context, v *pdfDocument) []widget.MenuItem {
	paintColor := v.correctionInk
	if paintColor.A == 0 {
		paintColor = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	}
	pick := func(col color.NRGBA) {
		v.correctionInk = col
		_ = s.reg.Run("pd:parity:correction")
	}
	line := func(dashed, rounded bool) {
		s.armPDFGraphic(v, engine.Graphic{Shape: "line", Width: 8, Color: paintColor, RoundCap: rounded, Dashed: dashed})
	}
	return []widget.MenuItem{
		{Label: i18n.T("pdf.dropdown.moreColors"), Run: func() { openPDFColorDialog(v, paintColor, pick) }},
		{Label: i18n.T("pdf.dropdown.eyedropper"), Run: func() { s.armPDFColorSample(v, pick) }},
		{Label: i18n.T("pdf.dropdown.lineCorrection"), Sub: func() []widget.MenuItem {
			return []widget.MenuItem{
				{Label: i18n.T("pdf.dropdown.roundCap"), Run: func() { line(false, true) }},
				{Label: i18n.T("pdf.dropdown.flatCap"), Run: func() { line(false, false) }},
				{Label: i18n.T("pdf.dropdown.lineStyle"), Sub: func() []widget.MenuItem {
					return []widget.MenuItem{
						{Label: i18n.T("pdf.dropdown.solid"), Run: func() { line(false, false) }},
						{Label: i18n.T("pdf.dropdown.dashed"), Run: func() { line(true, false) }},
					}
				}},
			}
		}},
		s.pdfRibbonMenuAction(c, "pdf.dropdown.rectCorrection", "shape", "pd:parity:correction"),
	}
}

func (s *Shell) finishPDFGraphic(v *pdfDocument, g *pdfGesture) bool {
	if g.tool != "graphic" {
		return false
	}
	w, h := v.Sizes[g.page][0], v.Sizes[g.page][1]
	clamp := func(p engine.Point) engine.Point {
		return engine.Point{X: min(w, max(0, p.X)), Y: min(h, max(0, p.Y))}
	}
	graphic := v.graphic
	graphic.From, graphic.To = clamp(g.start), clamp(g.end)
	if graphic.From != graphic.To {
		s.runPDFRewrite(v, "", false, func(ctx context.Context, doc engine.Doc) ([]byte, error) {
			return engine.AddPDFGraphic(ctx, doc, g.page, graphic)
		})
	}
	return true
}
