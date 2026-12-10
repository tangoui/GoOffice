package docx

import (
	"path/filepath"
	"testing"
)

func TestCoverRoundTrip(t *testing.T) {
	d := New()
	d.ReplaceBlocks(0, 0, NewCoverPage("Title", "Subtitle", "Author"))
	d.InsertParagraph(len(d.Body), &Paragraph{Inlines: []Inline{&Run{Text: "Document body"}}})
	name := filepath.Join(t.TempDir(), "cover.docx")
	if err := d.Save(t.Context(), name); err != nil {
		t.Fatal(err)
	}
	saved, err := Open(t.Context(), name)
	if err != nil {
		t.Fatal(err)
	}
	title, author := saved.Body[0].(*Paragraph), saved.Body[2].(*Paragraph)
	if title.Text() != "Title" || title.Props.Align != "center" || title.Inlines[0].(*Run).Props.SizeHalfPt != 64 ||
		author.Text() != "Author\n" || author.Inlines[1].(*Run).BreakTypes[0] != "page" {
		t.Fatalf("saved cover has lost its title formatting or page break: %q / %q", title.Text(), author.Text())
	}
}
