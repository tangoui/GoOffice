package pptx

import (
	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/spelling"
)

type SpellingIssue struct {
	Slide, ShapeID int
	Word           string
}

func (p *Presentation) SpellingIssues(limit int) []SpellingIssue {
	var out []SpellingIssue
	for index, slide := range p.Slides {
		walkShapes(slide.Shapes, func(shape Shape) {
			check := func(body *dml.TextBody) {
				if body == nil || len(out) >= limit {
					return
				}
				for _, issue := range spelling.Check(body.PlainText()) {
					out = append(out, SpellingIssue{Slide: index, ShapeID: shapeID(shape), Word: issue.Word})
					if len(out) == limit {
						break
					}
				}
			}
			switch shape := shape.(type) {
			case *SpShape:
				check(shape.Text)
			case *GraphicFrame:
				if shape.Table != nil {
					for _, row := range shape.Table.Rows {
						for _, cell := range row.Cells {
							check(cell.Text)
						}
					}
				}
			}
		})
		if len(out) >= limit {
			break
		}
	}
	return out
}
