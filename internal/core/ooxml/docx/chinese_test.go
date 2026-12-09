package docx

import (
	"context"
	"path/filepath"
	"testing"
)

func TestPinyinRubyRoundTrip(t *testing.T) {
	d := New()
	p := &Paragraph{}
	d.ReplaceBlocks(0, 0, []Block{p})
	d.EditParagraph(p, p.Props, []Inline{
		&Run{Text: "银行", Ruby: "yín háng"},
		&Run{Text: "甲", Enclosure: "○"},
		&Run{Text: "上下一体", Props: RunProps{Combine: true}},
	})
	grid, err := NewManuscriptGrid(d.Sections[0], "linesAndChars", 20, 20)
	if err != nil {
		t.Fatal(err)
	}
	d.Sections[0].Grid = grid
	d.SetSections(d.Sections)
	path := filepath.Join(t.TempDir(), "type.docx")
	if err := d.Save(context.Background(), path); err != nil {
		t.Fatal(err)
	}
	got, err := Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	r := got.Body[0].(*Paragraph).Inlines
	if r[0].(*Run).Text != "银行" || r[0].(*Run).Ruby != "yín háng" ||
		r[1].(*Run).Enclosure != "○" || !r[2].(*Run).Props.Combine || got.Sections[0].Grid != grid {
		t.Fatalf("round trip lost typography: %+v, %+v", r, got.Sections[0])
	}
}
