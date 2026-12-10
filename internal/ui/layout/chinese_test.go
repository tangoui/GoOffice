package layout

import (
	"math"
	"testing"

	"onepage-office/internal/core/ooxml/docx"
)

func TestEnclosedCharsRender(t *testing.T) {
	box := LayoutPara(Para{Runs: []Run{{Text: "甲", Enclosure: "○", SizePt: 12}}}, 100, fakeShaper{})
	span := box.Lines[0].Spans[0]
	if span.Typography == nil || span.Typography.Enclosure != "○" || span.Width <= 12 {
		t.Fatalf("missing enclosing shape: %+v", span)
	}
}

func TestTwoLinesInOne(t *testing.T) {
	box := LayoutPara(Para{Runs: []Run{{Text: "上下相合", Combine: true, SizePt: 12}}}, 100, fakeShaper{})
	span := box.Lines[0].Spans[0]
	if span.Typography == nil || len(span.Typography.Top) != 2 || len(span.Typography.Bottom) != 2 ||
		span.Typography.Size >= span.SizePt || span.Width > 24 || span.End-span.Start != 4 {
		t.Fatalf("two-line text displaced or lost the original run: %+v", span)
	}
}

func TestManuscriptGrid(t *testing.T) {
	d := docx.New()
	d.ReplaceBlocks(0, 0, []docx.Block{&docx.Paragraph{Inlines: []docx.Inline{&docx.Run{Text: "甲乙丙丁戊己庚辛壬癸"}}}})
	grid, err := docx.NewManuscriptGrid(d.Sections[0], "linesAndChars", 20, 5)
	if err != nil {
		t.Fatal(err)
	}
	d.Sections[0].Grid = grid
	got := LayoutDoc(d, fakeShaper{}, Options{})
	page := got.Pages[0]
	p := page.Body[0].(ParaBox)
	if len(p.Lines) != 2 || p.Lines[0].End != 5 || p.Lines[0].Height < float64(grid.LinePitch)/20 {
		t.Fatalf("expected five-character lines aligned to the grid: %+v", p.Lines)
	}
}

func TestManuscriptGridPreservesParagraphLineRules(t *testing.T) {
	doc := docx.New()
	doc.Sections[0].Grid = docx.ManuscriptGrid{Type: "lines", LinePitch: 300}
	off := false
	for _, props := range []docx.ParaProps{
		{Line: 200, LineRule: "exact"},
		{Line: 600, LineRule: "atLeast"},
		{Line: 360, LineRule: "auto", SnapToGrid: &off},
		{Line: 360, LineRule: "auto"},
	} {
		doc.InsertParagraph(len(doc.Body), &docx.Paragraph{Props: props, Inlines: []docx.Inline{&docx.Run{Text: "Text", Props: docx.RunProps{SizeHalfPt: 24}}}})
	}
	page := LayoutDoc(doc, fakeShaper{}, Options{}).Pages[0]
	for i, want := range []float64{10, 30, 18, 30} {
		if got := page.Body[i].(ParaBox).Lines[0].Height; math.Abs(got-want) > 1e-8 {
			t.Errorf("paragraph %d line height = %g, want %g", i, got, want)
		}
	}
}
