package docview

import (
	"reflect"
	"testing"
	"time"

	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/ui/layout"
)

type fixedWidth struct{}

func (fixedWidth) Shape(r []rune, _ layout.FontSpec, _ float64) []layout.Glyph {
	g := make([]layout.Glyph, len(r))
	for i, v := range r {
		g[i] = layout.Glyph{Rune: v, Advance: 10, Cluster: i}
	}
	return g
}

func at(block, offset int) Pos { return Pos{Path: []int{block}, Offset: offset} }

func TestStatusWordsTracksTypingAndUndo(t *testing.T) {
	e := editor("Alpha", "中文")
	check := func(want int) {
		t.Helper()
		if cached, full := e.StatusWords(), e.WordCount().Words; cached != want || full != want {
			t.Fatalf("cached %d, full %d, want %d", cached, full, want)
		}
	}
	check(3)
	e.SetCaret(at(0, 5), false)
	e.Type(" Beta", time.Now())
	check(4)
	if !e.Undo() {
		t.Fatal("typing could not be undone")
	}
	check(3)
	if !e.Redo() {
		t.Fatal("typing could not be redone")
	}
	check(4)
}

func editor(lines ...string) *Editor {
	d := docx.New()
	for _, line := range lines {
		d.InsertParagraph(len(d.Body), &docx.Paragraph{Inlines: []docx.Inline{&docx.Run{Text: line}}})
	}
	return New(d, fixedWidth{}, layout.Options{})
}

func TestCaretNavigation(t *testing.T) {
	e := editor("hello world", "第二段")
	e.SetCaret(at(0, 0), false)
	for _, check := range []struct {
		move Movement
		want Pos
	}{
		{Right, at(0, 1)}, {WordRight, at(0, 6)}, {LineEnd, at(0, 11)},
		{Right, at(1, 0)}, {Right, at(1, 1)}, {Up, at(0, 1)},
		{DocEnd, at(1, 3)}, {DocStart, at(0, 0)},
	} {
		e.Move(check.move, false)
		if !reflect.DeepEqual(e.Selection.Focus, check.want) {
			t.Fatalf("%v moved to %+v, want %+v", check.move, e.Selection.Focus, check.want)
		}
	}
}

func TestWordSelection(t *testing.T) {
	e := editor("会员 office 文档")
	e.SelectWord(at(0, 5))
	if got := e.SelectedText(); got != "office" {
		t.Fatalf("selected %q", got)
	}
	e.SelectParagraph(at(0, 2))
	if got := e.SelectedText(); got != "会员 office 文档" {
		t.Fatalf("selected paragraph %q", got)
	}
}

func TestTypingMergesUndo(t *testing.T) {
	e := editor("原")
	e.SetCaret(at(0, 1), false)
	start := time.Unix(1, 0)
	e.Type("汉", start)
	e.Type("字", start.Add(100*time.Millisecond))
	if got := e.Paragraph(at(0, 0)).Text(); got != "原汉字" {
		t.Fatalf("typing produced %q", got)
	}
	if !e.Undo() || e.Paragraph(at(0, 0)).Text() != "原" || e.Undo() {
		t.Fatal("typing did not undo in one step")
	}
	if !e.Redo() || e.Paragraph(at(0, 0)).Text() != "原汉字" {
		t.Fatal("redo did not restore typing")
	}
}

func TestEnterSplitsParagraphKeepsStyle(t *testing.T) {
	e := editor("前后")
	p := e.Paragraph(at(0, 0))
	p.Props.StyleID = "Heading2"
	p.Inlines[0].(*docx.Run).SetProps(docx.RunProps{Bold: true})
	e.SetCaret(at(0, 1), false)
	e.Enter(false)
	if len(e.Document.Body) != 2 {
		t.Fatalf("paragraph count = %d", len(e.Document.Body))
	}
	p, q := e.Paragraph(at(0, 0)), e.Paragraph(at(1, 0))
	if p.Text() != "前" || q.Text() != "后" || q.Props.StyleID != "Heading2" || !q.Inlines[0].(*docx.Run).Props.Bold {
		t.Fatalf("split = %q / %q, props %+v", p.Text(), q.Text(), q.Props)
	}
	e.Enter(true)
	if len(e.Document.Body) != 2 || q.Text() != "\n后" {
		t.Fatal("Shift+Enter should create a line break in the new paragraph")
	}
}

func TestIMECompositionLayout(t *testing.T) {
	e := editor("甲丁")
	e.SetCaret(at(0, 1), false)
	e.SetComposition("乙丙", 1)
	page := e.VisibleLayout().Pages[0]
	preview := page.Body[0].(layout.ParaBox)
	if got := (layout.Para{Runs: preview.Runs}).Text(); got != "甲乙丙丁" {
		t.Fatalf("preview text = %q", got)
	}
	if caret := e.DisplayCaret(); caret.Offset != 2 {
		t.Fatalf("composition caret = %+v", caret)
	}
	if e.Paragraph(at(0, 0)).Text() != "甲丁" || e.Undo() {
		t.Fatal("composition changed the document or history")
	}
	e.SetComposition("", 0)
	if e.VisibleLayout() != e.Layout || e.DisplayCaret().Offset != 1 {
		t.Fatal("cancel did not restore committed layout and caret")
	}
	e.SetComposition("乙", 1)
	e.Type("乙", time.Now())
	if e.Paragraph(at(0, 0)).Text() != "甲乙丁" || !e.Undo() || e.Paragraph(at(0, 0)).Text() != "甲丁" {
		t.Fatal("committed IME text did not undo in one step")
	}
}

func TestDeleteAcrossParagraphsMerges(t *testing.T) {
	e := editor("甲乙", "中间", "丙丁")
	e.SetCaret(at(0, 1), false)
	e.SetCaret(at(2, 1), true)
	e.Delete(false)
	if len(e.Document.Body) != 1 || e.Paragraph(at(0, 0)).Text() != "甲丁" {
		t.Fatalf("merged content = %+v", e.Document.Body)
	}
	if !e.Undo() || len(e.Document.Body) != 3 || e.Paragraph(at(1, 0)).Text() != "中间" {
		t.Fatal("undo did not restore structure")
	}
}
