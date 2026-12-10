package docx

import (
	"path/filepath"
	"testing"
)

func TestStyleEditRoundTrip(t *testing.T) {
	file := filepath.Join(t.TempDir(), "styles.docx")
	d := New()
	style := Style{ID: "OnePageStyle1", Name: "Editorial", Kind: "paragraph",
		Run: RunProps{SizeHalfPt: 26, Italic: true}}
	d.EnsureStyle(style)
	d.InsertParagraph(0, &Paragraph{Props: ParaProps{StyleID: style.ID}, Inlines: []Inline{&Run{Text: "Body"}}})
	if err := d.Save(t.Context(), file); err != nil {
		t.Fatal(err)
	}
	d, err := Open(t.Context(), file)
	if err != nil {
		t.Fatal(err)
	}
	style = d.Styles.ByID[style.ID]
	style.Name, style.Run.SizeHalfPt = "Editorial Modified", 48
	d.SetStyle(style.ID, &style)
	if err := d.Save(t.Context(), file); err != nil {
		t.Fatal(err)
	}
	d, err = Open(t.Context(), file)
	if err != nil {
		t.Fatal(err)
	}
	got := d.Styles.ByID[style.ID]
	if got.Name != style.Name || got.Run.SizeHalfPt != 48 || !got.Run.Italic {
		t.Fatalf("saved style = %+v", got)
	}
	if p := d.Body[0].(*Paragraph); p.Props.StyleID != style.ID {
		t.Fatalf("saved paragraph style = %q", p.Props.StyleID)
	}
}
