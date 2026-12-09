package docx

import (
	"path/filepath"
	"testing"
)

func TestEquationEditorRoundTrip(t *testing.T) {
	input := `x=\frac{-b+\sqrt{b^2-4ac}}{2a}`
	eq, err := ParseEquation(input)
	if err != nil {
		t.Fatal(err)
	}
	if eq.Node.Child(mathNS, "f") == nil {
		t.Fatal("fraction is missing from the OMML tree")
	}
	doc := New()
	doc.ReplaceBlocks(0, len(doc.Body), []Block{&Paragraph{Inlines: []Inline{eq}}})
	path := filepath.Join(t.TempDir(), "equation.docx")
	if err := doc.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	saved, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := saved.Body[0].(*Paragraph).Inlines[0].(*Equation)
	if !ok || got.Linear() != `x=\frac{-b+\sqrt{b^{2}-4ac}}{2a}` {
		t.Fatalf("equation = %+v", got)
	}
}
