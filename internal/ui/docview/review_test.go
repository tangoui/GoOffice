package docview

import (
	"testing"

	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/ui/layout"
)

func TestTrackedDeleteAcrossParagraphs(t *testing.T) {
	for _, accept := range []bool{false, true} {
		e := editor("甲乙", "中间", "丙丁")
		e.SetTrackChanges(true)
		e.SetCaret(at(0, 1), false)
		e.SetCaret(at(2, 1), true)
		e.Delete(false)
		if len(e.Document.Body) != 3 || len(e.Document.Revisions()) != 1 {
			t.Fatalf("pending deletion lost blocks or grouping: %#v", e.Document.Revisions())
		}
		d := roundTrip(t, e)
		if len(d.Revisions()) != 1 {
			t.Fatalf("reopened revisions: %#v", d.Revisions())
		}
		e = New(d, fixedWidth{}, layout.Options{})
		e.ResolveRevision(d.Revisions()[0].ID, false, accept)
		if accept {
			if len(d.Body) != 1 || d.Body[0].(*docx.Paragraph).Text() != "甲丁" {
				t.Fatalf("accepted deletion left %+v", d.Body)
			}
		} else if len(d.Body) != 3 || d.Body[1].(*docx.Paragraph).Text() != "中间" {
			t.Fatal("reject did not restore paragraphs")
		}
		if len(d.Revisions()) != 0 || !e.Undo() || len(d.Revisions()) != 1 {
			t.Fatal("review transition was not undoable")
		}
	}
}

func TestTrackViewModes(t *testing.T) {
	e := editor("原字")
	e.SetTrackChanges(true)
	e.SetCaret(at(0, 0), false)
	e.SetCaret(at(0, 1), true)
	e.Type("新", timeZero)
	for _, check := range []struct {
		mode layout.RevisionView
		text string
	}{
		{layout.Final, "新字"}, {layout.Markup, "原新字"}, {layout.Original, "原字"},
	} {
		e.SetRevisionDisplay(check.mode)
		if got := textOf(e.Layout.Pages[0].Body); got != check.text {
			t.Fatalf("mode %v = %q", check.mode, got)
		}
	}
}

func TestReplaceAllUndo(t *testing.T) {
	e := editor("Cat cats cat", "CAT cAt")
	n := e.ReplaceAll(FindOptions{Query: "cat", WholeWord: true}, "狗")
	if n != 4 || e.Paragraph(at(0, 0)).Text() != "狗 cats 狗" || e.Paragraph(at(1, 0)).Text() != "狗 狗" {
		t.Fatalf("replaced %d: %q / %q", n, e.Paragraph(at(0, 0)).Text(), e.Paragraph(at(1, 0)).Text())
	}
	if !e.Undo() || e.Paragraph(at(0, 0)).Text() != "Cat cats cat" || e.Paragraph(at(1, 0)).Text() != "CAT cAt" {
		t.Fatal("replace all did not undo together")
	}
	if m := e.Find(FindOptions{Query: "C?t", CaseSensitive: true, Wildcard: true}); len(m) != 1 {
		t.Fatalf("case-sensitive wildcard matches = %d", len(m))
	}
}

func TestOriginalViewCaretUsesEditableOffset(t *testing.T) {
	e := editor("甲乙丙")
	e.Document.SetTrackChanges(true)
	e.SetCaret(at(0, 1), false)
	e.SetCaret(at(0, 2), true)
	e.Type("新词", timeZero)
	e.SetRevisionDisplay(layout.Original)
	page, caret, _, ok := e.VisualCaret(at(0, 4))
	if !ok {
		t.Fatal("no visual caret in original view")
	}
	pos, ok := e.HitTest(page, caret.X, caret.Y+caret.H/2)
	if !ok || Compare(pos, at(0, 4)) != 0 {
		t.Fatalf("original-view hit = %+v", pos)
	}
}
