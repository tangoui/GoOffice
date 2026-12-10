package docview

import (
	"path/filepath"
	"testing"

	"onepage-office/internal/core/ooxml/docx"
)

func TestStyleGalleryApplies(t *testing.T) {
	e := editor("标题")
	e.ApplyStyle("Heading2")
	if got := e.Paragraph(at(0, 0)).Props.StyleID; got != "Heading2" || len(e.Layout.Headings) != 1 {
		t.Fatalf("style = %q, headings = %+v", got, e.Layout.Headings)
	}
	file := filepath.Join(t.TempDir(), "style.docx")
	if err := e.Document.Save(t.Context(), file); err != nil {
		t.Fatal(err)
	}
	d, err := docx.Open(t.Context(), file)
	if err != nil {
		t.Fatal(err)
	}
	if d.Body[0].(*docx.Paragraph).Props.StyleID != "Heading2" || d.Styles.ByID["Heading2"].Run.SizeHalfPt == 0 {
		t.Fatal("saved document lost its style")
	}
}

func TestRulerIndentDrag(t *testing.T) {
	e := editor("正文")
	e.SetRulerIndent(FirstIndent, 26.5)
	got := e.Paragraph(at(0, 0)).Props
	if got.IndentFirstTwips != 530 {
		t.Fatalf("indent = %+v", got)
	}
	if !e.Undo() || e.Paragraph(at(0, 0)).Props.IndentFirstTwips != 0 {
		t.Fatal("ruler change was not undoable")
	}
}

func TestFormatPainterSticky(t *testing.T) {
	e := editor("源", "第一", "第二")
	e.SelectParagraph(at(0, 0))
	e.FormatText(func(p *docx.RunProps) { p.Bold = true })
	e.StartPainter(true)
	for i := 1; i < 3; i++ {
		e.SelectParagraph(at(i, 0))
		if !e.ApplyPainter() || !e.CurrentFont().Bold {
			t.Fatalf("format not applied to paragraph %d", i)
		}
	}
	if !e.PainterActive() {
		t.Fatal("sticky painter stopped")
	}
	e.StartPainter(false)
	e.SelectParagraph(at(1, 0))
	e.ApplyPainter()
	if e.PainterActive() {
		t.Fatal("single use painter remained active")
	}
}

func TestWordCountCJK(t *testing.T) {
	e := editor("甲乙 hello-world 2027年", "A BＣ笨")
	stats := e.WordCount()
	if stats.Words != 9 || stats.CJK != 4 || stats.Western != 5 || stats.Paragraphs != 2 {
		t.Fatalf("unexpected counts: %+v", stats)
	}
}
