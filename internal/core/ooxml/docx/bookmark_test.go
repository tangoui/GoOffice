package docx

import (
	"path/filepath"
	"testing"
)

func TestBookmarkRoundTrip(t *testing.T) {
	d := New()
	start, end, err := d.NewBookmark("章节_1")
	if err != nil {
		t.Fatal(err)
	}
	d.InsertParagraph(0, &Paragraph{Inlines: []Inline{start, &Run{Text: "Bookmarked"}, end}})
	if _, _, err := d.NewBookmark("章节_1"); err == nil {
		t.Fatal("duplicate bookmark accepted")
	}
	if _, _, err := d.NewBookmark("invalid bookmark"); err == nil {
		t.Fatal("invalid bookmark accepted")
	}
	name := filepath.Join(t.TempDir(), "bookmark.docx")
	if err := d.Save(t.Context(), name); err != nil {
		t.Fatal(err)
	}
	saved, err := Open(t.Context(), name)
	if err != nil {
		t.Fatal(err)
	}
	inlines := saved.Body[0].(*Paragraph).Inlines
	id, label, opening, ok := saved.BookmarkMarker(inlines[0])
	endID, _, ending, endOK := saved.BookmarkMarker(inlines[2])
	if !ok || !endOK || id != endID || !opening || ending || label != "章节_1" {
		t.Fatalf("saved bookmark pair = %q:%q:%v %q:%v", id, label, opening, endID, ending)
	}
}
