package docx

import (
	"path/filepath"
	"testing"
)

func TestCommentReplyAndResolveRoundTrip(t *testing.T) {
	doc := New()
	note := &Paragraph{}
	note.SetText("comment anchor")
	doc.ReplaceBlocks(0, len(doc.Body), []Block{note})
	id := doc.AddComment(RangeRef{StartBlock: 0, EndBlock: 0, EndInline: 1}, "甲", "初稿")
	reply := doc.ReplyToComment(id, "乙", "已修改")
	if reply < 0 || !doc.ResolveComment(id, true) {
		t.Fatal("failed to update thread")
	}
	path := filepath.Join(t.TempDir(), "thread.docx")
	if err := doc.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	out, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Comments) != 2 || !out.Comments[0].Resolved || !out.Comments[1].Reply ||
		out.Comments[1].ParentID != id || out.Comments[1].Text != "已修改" {
		t.Fatalf("round trip: %+v", out.Comments)
	}
}
