package docx

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestCrossReferenceRoundTrip(t *testing.T) {
	d := New()
	caption := &Paragraph{Inlines: d.NewCaption("图", "源数据")}
	d.ReplaceBlocks(0, len(d.Body), []Block{caption})
	target := d.Captions()[0]
	ref := d.CrossReference(target.Bookmark)
	d.ReplaceBlocks(1, 1, []Block{&Paragraph{Inlines: []Inline{ref}}})
	path := filepath.Join(t.TempDir(), "ref.docx")
	if err := d.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	saved, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	field, ok := saved.Body[1].(*Paragraph).Inlines[0].(*Field)
	if !ok || !strings.HasPrefix(field.Instruction, "REF "+target.Bookmark) || saved.ReferenceText(target.Bookmark) != "图 1 源数据" {
		t.Fatalf("reference = %+v", field)
	}
}
