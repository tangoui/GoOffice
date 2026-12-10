package shell

import (
	"image/color"
	"math"
	"slices"

	"github.com/tangoui/tango/ui"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/pdfview"
	"onepage-office/internal/ui/widget"
)

var defaultPDFInk = color.NRGBA{R: 229, G: 72, B: 77, A: 255}
var pdfTools = i18n.ByLocale(func() map[string]string {
	return map[string]string{
		"select": i18n.T("ribbon.toolbar.select"), "hand": i18n.T("ribbon.toolbar.handTool"), "hl": i18n.T("ribbon.toolbar.highlight2"), "ul": i18n.T("ribbon.toolbar.underline"), "st": i18n.T("ribbon.toolbar.strikethrough"), "note": i18n.T("ribbon.toolbar.stickyNote"), "pen": i18n.T("ribbon.toolbar.pen"),
		"rect": i18n.T("ribbon.toolbar.rectangle"), "ellipse": i18n.T("ribbon.toolbar.oval"), "line": i18n.T("pdf.side.line"), "arrow": i18n.T("ribbon.toolbar.arrow"), "text": i18n.T("ribbon.toolbar.textBox"), "img": i18n.T("ribbon.toolbar.addPicture"), "link": i18n.T("ribbon.toolbar.addLink"), "redact": i18n.T("ribbon.toolbar.redact"),
	}
})

func pdfTool(v *pdfDocument) string {
	if v.Tool == "" {
		return "select"
	}
	return v.Tool
}

func (s *Shell) registerPDFTools(add func(command.Command)) {
	for _, tool := range []string{"select", "hand", "hl", "ul", "st", "note", "pen", "rect", "ellipse", "line", "arrow", "text", "img", "link", "redact"} {
		add(command.Command{ID: "tool:" + tool, Label: pdfTools()[tool], Enabled: func() bool { return s.pdfToolAllowed(tool) },
			Run: func(string) { s.setPDFTool(s.activePDF(), tool) }, Checked: func() bool { return s.activePDF() != nil && pdfTool(s.activePDF()) == tool }})
	}
	s.registerPDFRedaction(add)
	s.registerPDFAdvanced(add)
	s.registerPDFAppearance(add)
	s.registerPDFConversions(add)
	s.registerPDFParityReading(add)
	s.registerPDFParityPages(add)
	s.registerPDFPageContent(add)
	s.registerPDFGraphic(add)
	s.registerPDFContentDropdowns(add)
	s.registerPDFParityConversion(add)
	s.registerPDFRibbonBatch(add)
	s.registerPDFAnnotationManagement(add)
	s.registerPDFFormFilling(add)
	s.registerPDFFormEditing(add)
	add(command.Command{ID: "pd:showann", Label: i18n.T("ribbon.toolbar.showComments"), Enabled: func() bool { return s.activePDF() != nil }, Run: func(string) {
		v := s.activePDF()
		v.HideAnnots = !v.HideAnnots
	}, Checked: func() bool { return s.activePDF() != nil && !s.activePDF().HideAnnots }})
	add(command.Command{ID: "annlist", Label: i18n.T("ribbon.toolbar.commentsList"), Enabled: func() bool { return s.activePDF() != nil }, Run: func(string) {
		v := s.activePDF()
		s.flags["pdfSide"] = true
		v.SideTab = 2
		s.loadPDFAnnots(v)
	}})
	add(command.Command{ID: "pd:delall", Label: i18n.T("ribbon.toolbar.deleteAll"), Enabled: s.pdfEditable, Run: func(string) {
		v := s.activePDF()
		s.loadPDFAnnots(v)
		if len(v.annotations) == 0 {
			widget.Toast(i18n.T("pdf.tools.noComments"))
		} else {
			v.deleteAllAnnots = true
		}
	}})
}

func (s *Shell) pdfToolAllowed(tool string) bool {
	v := s.activePDF()
	return v != nil && (v.fixed == nil || tool == "select" || tool == "hand")
}

func (s *Shell) setPDFTool(v *pdfDocument, tool string) {
	if v.fixed != nil && tool != "select" && tool != "hand" {
		return
	}
	v.Tool = tool
	v.colorSample = nil
	v.SelectedAnnot = ""
	if tool != "select" && !textMarkup(tool) {
		v.Selection = pdfview.TextSelection{}
	}
}

func (s *Shell) pdfRibbonMenuAction(c *ui.Context, labelKey, icon, action string) widget.MenuItem {
	enabled, _, _ := s.reg.State(action)
	return widget.MenuItem{
		Label: i18n.T(labelKey), Icon: icon, Disabled: !enabled,
		Run: func() { s.run(c, action) },
	}
}

func (s *Shell) pdfShapeMenu() []widget.MenuItem {
	items := make([]widget.MenuItem, 0, 4)
	for i, tool := range []string{"rect", "ellipse", "line", "arrow"} {
		icon := []string{"shape", "shape", "pen", "next"}[i]
		items = append(items, widget.MenuItem{Label: pdfTools()[tool], Icon: icon, Checked: pdfTool(s.activePDF()) == tool, Run: func() { s.setPDFTool(s.activePDF(), tool) }})
	}
	return items
}

func textMarkup(tool string) bool { return tool == "hl" || tool == "ul" || tool == "st" }

func buildPDFAnnot(tool string, start, end engine.Point, path []engine.Point, selection pdfview.TextSelection, ink color.NRGBA, width float64) (engine.Annot, bool) {
	if ink.A == 0 {
		ink = defaultPDFInk
	}
	if width <= 0 {
		width = 2
	}
	a := engine.Annot{Author: i18n.T("docview.me"), Color: ink, Width: width, Opacity: 1}
	switch tool {
	case "hl", "ul", "st":
		if len(selection.Rects) == 0 {
			return engine.Annot{}, false
		}
		a.Type = map[string]string{"hl": "highlight", "ul": "underline", "st": "strike"}[tool]
		a.Contents, a.QuadRects = selection.Text, slices.Clone(selection.Rects)
		a.Rect = a.QuadRects[0]
		for _, r := range a.QuadRects[1:] {
			a.Rect = unionPDFRect(a.Rect, r)
		}
		if tool == "hl" {
			a.Color = color.NRGBA{R: 255, G: 214, A: 107}
		} else if tool == "ul" {
			a.Color = color.NRGBA{R: 43, G: 108, B: 240, A: 255}
		}
	case "areaHighlight":
		if math.Abs(end.X-start.X) < 3 || math.Abs(end.Y-start.Y) < 3 {
			return engine.Annot{}, false
		}
		a.Type, a.Rect, a.Color = "highlight", pdfRect(start, end), pdfHighlightColors[0]
		a.QuadRects = []engine.Rect{a.Rect}
	case "note":
		a.Type, a.Color = "note", color.NRGBA{R: 255, G: 184, A: 255}
		a.Rect = pdfRect(start, engine.Point{X: start.X + 18, Y: start.Y + 18})
	case "rect", "ellipse", "link", "redact":
		a.Type = tool
		if math.Hypot(end.X-start.X, end.Y-start.Y) < 3 {
			end = engine.Point{X: start.X + 90, Y: start.Y + 45}
		}
		a.Rect = pdfRect(start, end)
		if tool == "link" {
			a.Color = color.NRGBA{R: 43, G: 108, B: 240, A: 255}
			a.Width = 1
		}
		if tool == "redact" {
			a.Color, a.Width = defaultPDFInk, 2
		}
	case "text", "typewriter", "img":
		a.Type = tool
		if tool == "img" {
			a.Type = "image"
		} else {
			a.Type = "text"
			a.Color = color.NRGBA{R: 17, G: 24, B: 39, A: 255}
			a.FontSize = 12
		}
		a.Rect = pdfRect(start, engine.Point{X: start.X + 160, Y: start.Y + 48})
		if tool == "typewriter" {
			a.Rect = pdfRect(start, engine.Point{X: start.X + 240, Y: start.Y + 19})
		}
	case "line", "arrow", "pen":
		a.Type = tool
		if start == end && tool != "pen" {
			return engine.Annot{}, false
		}
		a.Rect = pdfRect(start, end)
		if tool == "pen" {
			a.Type = "ink"
			a.Ink = [][]engine.Point{slices.Clone(path)}
			for _, pt := range path {
				a.Rect = unionPDFRect(a.Rect, pdfRect(pt, pt))
			}
		} else {
			a.Line = [2]engine.Point{start, end}
		}
		pad := max(5, 2*width)
		a.Rect.Min.X -= pad
		a.Rect.Min.Y -= pad
		a.Rect.Max.X += pad
		a.Rect.Max.Y += pad
	default:
		return engine.Annot{}, false
	}
	return a, true
}

func pdfRect(a, b engine.Point) engine.Rect {
	return engine.Rect{Min: engine.Point{X: min(a.X, b.X), Y: min(a.Y, b.Y)}, Max: engine.Point{X: max(a.X, b.X) + .01, Y: max(a.Y, b.Y) + .01}}
}

func unionPDFRect(a, b engine.Rect) engine.Rect {
	return engine.Rect{Min: engine.Point{X: min(a.Min.X, b.Min.X), Y: min(a.Min.Y, b.Min.Y)}, Max: engine.Point{X: max(a.Max.X, b.Max.X), Y: max(a.Max.Y, b.Max.Y)}}
}

func transformPDFAnnot(a engine.Annot, delta engine.Point, resize bool) engine.Annot {
	before := a.Rect
	if resize {
		a.Rect.Max.X = max(a.Rect.Min.X+10, a.Rect.Max.X+delta.X)
		a.Rect.Max.Y = max(a.Rect.Min.Y+8, a.Rect.Max.Y+delta.Y)
	} else {
		a.Rect.Min.X += delta.X
		a.Rect.Min.Y += delta.Y
		a.Rect.Max.X += delta.X
		a.Rect.Max.Y += delta.Y
	}
	width, height := before.Max.X-before.Min.X, before.Max.Y-before.Min.Y
	xScale, yScale := (a.Rect.Max.X-a.Rect.Min.X)/width, (a.Rect.Max.Y-a.Rect.Min.Y)/height
	point := func(pt engine.Point) engine.Point {
		return engine.Point{X: a.Rect.Min.X + (pt.X-before.Min.X)*xScale, Y: a.Rect.Min.Y + (pt.Y-before.Min.Y)*yScale}
	}
	if a.Line[0] != a.Line[1] {
		a.Line = [2]engine.Point{point(a.Line[0]), point(a.Line[1])}
	}
	a.QuadRects = slices.Clone(a.QuadRects)
	for i, r := range a.QuadRects {
		a.QuadRects[i] = engine.Rect{Min: point(r.Min), Max: point(r.Max)}
	}
	a.Ink = slices.Clone(a.Ink)
	for i, stroke := range a.Ink {
		a.Ink[i] = slices.Clone(stroke)
		for j, pt := range stroke {
			a.Ink[i][j] = point(pt)
		}
	}
	return a
}
