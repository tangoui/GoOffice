package docx

import (
	"path/filepath"
	"testing"
)

func TestDocumentComparePersistsRevisions(t *testing.T) {
	from, to := New(), New()
	put := func(d *Document, text ...string) {
		var blocks []Block
		for _, line := range text {
			p := &Paragraph{}
			p.SetText(line)
			blocks = append(blocks, p)
		}
		d.ReplaceBlocks(0, len(d.Body), blocks)
	}
	put(from, "unchanged", "before", "footer")
	put(to, "unchanged", "after", "footer")
	res := CompareDocuments(from, to)
	path := filepath.Join(t.TempDir(), "compare.docx")
	if err := res.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	out, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	changes := out.Revisions()
	if len(changes) != 2 || changes[0].Kind != RevisionDelete || changes[0].Text != "before" ||
		changes[1].Kind != RevisionInsert || changes[1].Text != "after" {
		t.Fatalf("comparison revisions = %+v", changes)
	}
}
