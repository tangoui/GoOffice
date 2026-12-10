package macro

import (
	"context"
	"errors"
	"testing"
	"time"

	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/sheet"
)

func TestJSMacroEditsCells(t *testing.T) {
	book := sheet.NewWorkbook()
	t.Cleanup(func() { _ = book.Close() })
	if err := book.Do(sheet.AddSheet{Name: "Summary"}); err != nil {
		t.Fatal(err)
	}
	result, err := RunJS(t.Context(), `
 const sheet = Application.ActiveWorkbook.Worksheets.Item("Summary");
 sheet.Range("A1:B2").Value = [[2, 3], [4, 5]];
 sheet.Cells(3, 1).Formula = "=SUM(A1:B2)";
 if (sheet.Range("B2").Value !== 5) throw Error("read after write");
 if (typeof require !== "undefined" || typeof fetch !== "undefined" || typeof process !== "undefined") throw Error("host API available");
 `, FromWorkbook(book))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Cells) != 5 || book.Sheet("Summary").Cell(0, 0).Value.Kind != sheet.Empty {
		t.Fatalf("unexpected changes: %+v", result)
	}
	if err := result.ApplyWorkbook(book); err != nil {
		t.Fatal(err)
	}
	if got := book.Sheet("Summary").Cell(2, 0).Formula; got != "SUM(A1:B2)" {
		t.Fatalf("formula = %q", got)
	}
}

func TestMacroUndo(t *testing.T) {
	book := sheet.NewWorkbook()
	t.Cleanup(func() { _ = book.Close() })
	result, err := RunJS(t.Context(), `Range("A1").Value = 1; Cells(2, 1).Value = 2;`, FromWorkbook(book))
	if err != nil {
		t.Fatal(err)
	}
	if err := result.ApplyWorkbook(book); err != nil {
		t.Fatal(err)
	}
	if !book.Undo() || book.ActiveSheet().Cell(0, 0).Value.Kind != sheet.Empty || book.ActiveSheet().Cell(1, 0).Value.Kind != sheet.Empty || book.Undo() {
		t.Fatal("expected one undo step for the whole macro")
	}
}

func TestMacroInfiniteLoopInterruptible(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := RunJS(ctx, `while (true) {}`, nil)
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("loop returned early: %v", err)
	case <-time.After(25 * time.Millisecond):
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("JavaScript did not stop")
	}
}

func TestMacroDisabledByDefault(t *testing.T) {
	var permission Permission
	if !errors.Is(permission.Check(), ErrDisabled) {
		t.Fatal("a new document must start disabled")
	}
	permission.Enable()
	if err := permission.Check(); err != nil {
		t.Fatal(err)
	}
	permission.SetBlocked(true)
	if !errors.Is(permission.Check(), ErrBlocked) {
		t.Fatal("policy must override consent")
	}
}

func TestJSMacroWordAndPresentation(t *testing.T) {
	word := docx.New()
	word.InsertParagraph(0, &docx.Paragraph{})
	result, err := RunJS(t.Context(), `Application.ActiveDocument.Paragraphs(1).Range.Text = "Word";`, FromWord(word))
	if err != nil || len(result.Paragraphs) != 1 || result.Paragraphs[0].Text != "Word" {
		t.Fatalf("%+v, %v", result, err)
	}
	deck := &pptx.Presentation{Slides: []*pptx.Slide{{Shapes: []pptx.Shape{&pptx.SpShape{ID: 2, Name: "Title"}}}}}
	result, err = RunJS(t.Context(), `Application.ActivePresentation.Slides.Item(1).Shapes.Item("Title").TextFrame.TextRange.Text = "Slides";`, FromPresentation(deck))
	if err != nil || len(result.Shapes) != 1 || result.Shapes[0].Text != "Slides" {
		t.Fatalf("%+v, %v", result, err)
	}
}

func TestJSFailureDiscardsChanges(t *testing.T) {
	book := sheet.NewWorkbook()
	t.Cleanup(func() { _ = book.Close() })
	result, err := RunJS(t.Context(), `Range("A1").Value = 2; throw Error("stop");`, FromWorkbook(book))
	if err == nil || len(result.Cells) != 0 {
		t.Fatalf("%+v, %v", result, err)
	}
}

func TestJSWordRangeUsesOffsets(t *testing.T) {
	word := docx.New()
	word.InsertParagraph(0, &docx.Paragraph{Inlines: []docx.Inline{&docx.Run{Text: "Start old end"}}})
	result, err := RunJS(t.Context(), `
 const r = Application.ActiveDocument.Range(6, 9);
 if (r.Text !== "old") throw Error("unexpected selection");
 r.Text = "new";
 `, FromWord(word))
	if err != nil || len(result.Paragraphs) != 1 || result.Paragraphs[0].Text != "Start new end" {
		t.Fatalf("%+v, %v", result, err)
	}
}

func BenchmarkJSMacroWrites100Cells(b *testing.B) {
	book := sheet.NewWorkbook()
	b.Cleanup(func() { _ = book.Close() })
	snapshot := FromWorkbook(book)
	for b.Loop() {
		if _, err := RunJS(b.Context(), `for (let i = 1; i <= 100; i++) Cells(i,1).Value = i;`, snapshot); err != nil {
			b.Fatal(err)
		}
	}
}
