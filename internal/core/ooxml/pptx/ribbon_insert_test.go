package pptx

import (
	"path/filepath"
	"testing"
)

func TestRibbonSlideLinkAndNumber(t *testing.T) {
	p := New()
	second := p.AddSlide(nil, 1)
	link := &SpShape{Name: "Link", Geom: "rect"}
	first := p.Slides[0]
	first.AddShape(link)
	if err := first.SetShapeHyperlink(link, "https://example.test/roadmap"); err != nil {
		t.Fatal(err)
	}
	if err := first.SetShapeHyperlink(link, "file:///tmp/roadmap"); err == nil {
		t.Fatal("accepted a file URL")
	}
	action := &SpShape{Name: "Action", Geom: "rect"}
	first.AddShape(action)
	if err := first.SetShapeSlideLink(action, second); err != nil {
		t.Fatal(err)
	}
	if !p.InsertSlideNumbers("Slide Number", false, 0) || p.InsertSlideNumbers("Slide Number", false, 0) {
		t.Fatal("expected one number per slide")
	}
	p.SetSlideOrder([]*Slide{second, first})
	name := filepath.Join(t.TempDir(), "linked.pptx")
	if err := p.Save(t.Context(), name); err != nil {
		t.Fatal(err)
	}
	opened, err := Open(t.Context(), name)
	if err != nil {
		t.Fatal(err)
	}
	slide := opened.Slides[1]
	var confirmed int
	for _, shape := range slide.Shapes {
		switch shape := shape.(type) {
		case *SpShape:
			switch shape.Name {
			case "Link":
				url, target := slide.ShapeLink(shape)
				if url != "https://example.test/roadmap" || target != nil {
					t.Fatalf("external link = %q, %v", url, target)
				}
				confirmed++
			case "Action":
				_, target := slide.ShapeLink(shape)
				if target != opened.Slides[0] {
					t.Fatal("internal link lost target after reorder")
				}
				confirmed++
			case "Slide Number":
				if run := shape.Text.Paras[0].Runs[0]; run.Kind != "fld" || run.FieldType != "slidenum" || run.Text != "2" {
					t.Fatalf("number field = %+v", run)
				}
				confirmed++
			}
		}
	}
	if confirmed != 3 {
		t.Fatalf("verified %d of 3 inserted shapes", confirmed)
	}
}
