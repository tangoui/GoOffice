package shell

import (
	"context"
	"testing"

	"gooffice/internal/ooxml/dml"
	"gooffice/internal/ooxml/pptx"
	"gooffice/internal/slideview"
)

func testPresentation(t *testing.T) *pptDocument {
	t.Helper()
	p, err := pptx.Open(context.Background(), "../ooxml/testdata/basic.pptx")
	if err != nil {
		t.Fatal(err)
	}
	return newPPTDocument(p)
}

func TestThumbReorder(t *testing.T) {
	v := testPresentation(t)
	first := v.p.Slides[0]
	third := v.p.Slides[2]
	if !v.reorder([]int{0}, 3) || v.p.Slides[2] != first || v.p.Slides[1] != third || v.index != 2 {
		t.Fatal("first thumbnail did not move to the last slot")
	}
}

func TestNewSlideUsesLayout(t *testing.T) {
	v := testPresentation(t)
	l := v.p.Layouts[1]
	if !v.addSlide(l) || v.current().Layout != l || len(v.current().Shapes) == 0 {
		t.Fatal("new slide did not inherit its layout")
	}
}

func TestTextEditCaret(t *testing.T) {
	v := testPresentation(t)
	s := v.current().Shapes[0].(*pptx.SpShape)
	v.startText(s.ID, slideview.Point{}, false)
	if !v.writeText("春季") || v.edit.pos.Offset != 18 || s.Text.PlainText() != "Quarterly update春季" {
		t.Fatalf("text edit left caret %+v and text %q", v.edit, s.Text.PlainText())
	}
	v.editTextKey("Left", false)
	v.writeText("新")
	if got := s.Text.PlainText(); got != "Quarterly update春新季" {
		t.Fatal(got)
	}
}

func TestAutofitModes(t *testing.T) {
	v := testPresentation(t)
	for _, mode := range []string{"normAutofit", "spAutoFit"} {
		s := &pptx.SpShape{ID: 20, Xfrm: dml.Xfrm{ExtCX: 880000, ExtCY: 260000},
			Text: &dml.TextBody{Fit: mode, Paras: []dml.Para{{Runs: []dml.Run{{SizeHundredthPt: 1800, Text: "a number of lines wrap in this narrow frame"}}}}}}
		v.current().AddShape(s)
		v.autofit(s)
		if mode == "normAutofit" && (s.Xfrm.ExtCY != 260000 || s.Text.FontScale >= 100000 || s.Text.FontScale <= 0) {
			t.Fatalf("shrink %+v %+v", s.Xfrm, s.Text)
		}
		if mode == "spAutoFit" && s.Xfrm.ExtCY <= 260000 {
			t.Fatalf("grow %+v", s.Xfrm)
		}
	}
}
func TestNotesEdit(t *testing.T) {
	v := testPresentation(t)
	if !v.setNotes("讲解重点") || v.current().Notes != "讲解重点" || !v.view().Undo() || v.current().Notes == "讲解重点" {
		t.Fatal("speaker notes edit or undo was lost")
	}
}
