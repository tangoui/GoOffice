package pptx

import (
	"bytes"
	"path/filepath"
	"testing"

	"onepage-office/internal/core/ooxml/dml"
)

func TestEquationRoundTrip(t *testing.T) {
	p := New()
	slide := p.Slides[0]
	shape := &SpShape{Name: "Equation", Xfrm: dml.Xfrm{OffX: 100, ExtCX: 2000000, ExtCY: 1000000}}
	if err := shape.SetEquation(`\frac{x^2}{2}`); err != nil {
		t.Fatal(err)
	}
	slide.AddShape(shape)
	path := filepath.Join(t.TempDir(), "equation.pptx")
	save := func(p *Presentation) *Presentation {
		t.Helper()
		if err := p.Save(t.Context(), path); err != nil {
			t.Fatal(err)
		}
		q, err := Open(t.Context(), path)
		if err != nil {
			t.Fatal(err)
		}
		return q
	}
	p = save(p)
	slide = p.Slides[0]
	shape = slide.Shapes[len(slide.Shapes)-1].(*SpShape)
	if shape.Equation == nil || shape.Equation.Linear() != `\frac{x^{2}}{2}` {
		t.Fatalf("reopened equation = %+v", shape.Equation)
	}
	var raw bytes.Buffer
	if err := slide.root.Encode(&raw); err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"AlternateContent", "Requires=\"a14\"", "a14:m", "m:oMath", "m:f", "Fallback", "(x²)/(2)"} {
		if !bytes.Contains(raw.Bytes(), []byte(value)) {
			t.Errorf("slide XML lacks %q", value)
		}
	}
	if err := shape.SetEquation(`\sqrt{y}`); err != nil {
		t.Fatal(err)
	}
	shape.Xfrm.OffX = 200
	slide.Touch()
	p = save(p)
	slide = p.Slides[0]
	shape = slide.Shapes[len(slide.Shapes)-1].(*SpShape)
	if shape.Equation == nil || shape.Equation.Linear() != `\sqrt{y}` || shape.Xfrm.OffX != 200 {
		t.Fatalf("edit did not round-trip: %+v", shape)
	}
}
