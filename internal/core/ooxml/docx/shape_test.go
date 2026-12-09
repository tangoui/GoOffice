package docx

import (
	"path/filepath"
	"testing"
)

func TestInsertedShapeRoundTrip(t *testing.T) {
	d := New()
	shape := &TextBox{Geometry: "triangle", WidthEMU: 1270000, HeightEMU: 950000}
	d.ReplaceBlocks(0, len(d.Body), []Block{&Paragraph{Inlines: []Inline{shape}}})
	file := filepath.Join(t.TempDir(), "shape.docx")
	if err := d.Save(t.Context(), file); err != nil {
		t.Fatal(err)
	}
	out, err := Open(t.Context(), file)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := out.Body[0].(*Paragraph).Inlines[0].(*TextBox)
	if !ok || got.Geometry != "triangle" || got.WidthEMU != 1270000 {
		t.Fatalf("reopened shape = %+v", got)
	}
}
