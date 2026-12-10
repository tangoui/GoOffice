package docx

import (
	"path/filepath"
	"testing"
)

func TestParagraphAppearanceRoundTrip(t *testing.T) {
	d := New()
	p := &Paragraph{Inlines: []Inline{&Run{Text: "Paragraph"}}}
	d.InsertParagraph(0, p)
	props := p.Props
	props.Shading = "DBEAFE"
	props.Borders = map[string]Border{"bottom": {Style: "single", Color: "334155", SizeEighthPt: 8, SpacePt: 2}}
	d.EditParagraph(p, props, p.Inlines)
	name := filepath.Join(t.TempDir(), "paragraph.docx")
	if err := d.Save(t.Context(), name); err != nil {
		t.Fatal(err)
	}
	saved, err := Open(t.Context(), name)
	if err != nil {
		t.Fatal(err)
	}
	got := saved.Body[0].(*Paragraph).Props
	if got.Shading != props.Shading || got.Borders["bottom"] != props.Borders["bottom"] {
		t.Fatalf("paragraph appearance did not survive save: %+v", got)
	}
	got.Shading, got.Borders = "", nil
	p = saved.Body[0].(*Paragraph)
	saved.EditParagraph(p, got, p.Inlines)
	if err := saved.Save(t.Context(), name); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(t.Context(), name)
	if err != nil {
		t.Fatal(err)
	}
	if got := reopened.Body[0].(*Paragraph).Props; got.Shading != "" || len(got.Borders) != 0 {
		t.Fatalf("removed paragraph appearance was retained: %+v", got)
	}
}
