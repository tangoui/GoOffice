package docview

import (
	"math"

	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/ui/layout"
)

// SetWebWidth wraps document content to a continuous viewing width in points.
func (e *Editor) SetWebWidth(points float64) {
	points = math.Round(points)
	if e.webWidth == points && (points == 0 || e.web != nil) {
		return
	}
	e.webWidth = points
	e.refreshWeb()
}

func (e *Editor) refreshWeb() {
	e.web = nil
	if e.webWidth <= 0 {
		return
	}
	doc := *e.Document
	doc.Sections = []docx.Section{{
		PageWTwips: int(max(200, e.webWidth) * 20), PageHTwips: 600000, Cols: 1,
		Margins: [4]int{640, 960, 640, 960},
	}}
	// Preserve the canonical document's sections and manual page breaks.
	e.web = layout.LayoutDoc(&doc, e.shaper, e.options)
	for i := range e.web.Pages {
		page := &e.web.Pages[i]
		lowest := page.Margins.Top
		for _, box := range page.Body {
			f := box.Bounds()
			lowest = max(lowest, f.Y+f.H)
		}
		page.Size.H = lowest + page.Margins.Bottom
	}
}
