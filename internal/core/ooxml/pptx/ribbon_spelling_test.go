package pptx

import (
	"testing"

	"onepage-office/internal/core/ooxml/dml"
)

func TestRibbonSpellingIssues(t *testing.T) {
	p := New()
	slide := p.AddSlide(nil, 1)
	shape := &SpShape{Text: &dml.TextBody{Paras: []dml.Para{{Runs: []dml.Run{{Text: "We will accom"}, {Text: "odate this."}}}}}}
	slide.AddShape(shape)
	issues := p.SpellingIssues(1)
	if len(issues) != 1 || issues[0] != (SpellingIssue{Slide: 1, ShapeID: shape.ID, Word: "accomodate"}) {
		t.Fatalf("issues = %+v", issues)
	}
}
