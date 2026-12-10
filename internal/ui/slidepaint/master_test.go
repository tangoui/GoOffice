package slidepaint

import (
	"image/color"
	"testing"

	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/pptx"
)

func TestMasterEditPropagates(t *testing.T) {
	p := pptx.New()
	m := p.Masters[0]
	a := p.AddSlide(p.Layouts[0], 1)
	b := p.AddSlide(p.Layouts[1], 2)
	for _, s := range []*pptx.Slide{a, b} {
		s.AddShape(&pptx.SpShape{Placeholder: &pptx.PH{Type: "body", Index: 99}})
	}
	frame := dml.Xfrm{OffX: 2000000, OffY: 1000000, ExtCX: 3000000, ExtCY: 500000}
	bg := dml.Paint{Kind: "solidFill", Color: dml.Color{Kind: "srgbClr", Value: "336699"}}
	if err := p.EditMaster(m, bg, []pptx.Shape{&pptx.SpShape{ID: 2, Placeholder: &pptx.PH{Type: "body"}, Xfrm: frame}}); err != nil {
		t.Fatal(err)
	}
	for _, s := range []*pptx.Slide{a, b} {
		if got := Thumbnail(s, p, 160, 90, Opt{}).At(0, 0); got != (color.RGBA{R: 0x33, G: 0x66, B: 0x99, A: 0xff}) {
			t.Errorf("background = %v", got)
		}
	}
	if got := ShapeTransform(a, p, a.Shapes[0].(*pptx.SpShape)); got != frame {
		t.Errorf("inherited placeholder = %+v", got)
	}
}
