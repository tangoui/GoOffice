package docx

import (
	"bytes"
	"slices"
	"testing"
	"time"
)

func TestAcceptRejectRevisions(t *testing.T) {
	for _, tc := range []struct {
		name      string
		edit      func(*Document)
		text      string
		remaining []int
	}{
		{"accept insert", func(d *Document) { d.Accept(1) }, "Inserted", []int{2}},
		{"reject delete", func(d *Document) { d.Reject(2) }, "InsertedRemoved", []int{1}},
		{"accept all", (*Document).AcceptAll, "Inserted", nil},
		{"reject all", (*Document).RejectAll, "Removed", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := openFixture(t, "basic.docx")
			tc.edit(d)
			out := savedDocument(t, d)
			if text := out.Body[11].(*Paragraph).Text(); text != tc.text {
				t.Fatalf("text = %q, want %q", text, tc.text)
			}
			var ids []int
			for _, r := range out.Revisions() {
				ids = append(ids, r.ID)
			}
			if !slices.Equal(ids, tc.remaining) {
				t.Fatalf("remaining IDs %v", ids)
			}
			if len(ids) == 0 && bytes.Contains(out.pkg.Part(out.main.name).Data(), []byte("<w:delText")) {
				t.Fatal("resolved deletion still contains delText")
			}
		})
	}
}

func TestTrackedEdit(t *testing.T) {
	d := openFixture(t, "basic.docx")
	d.SetTrackChanges(true)
	d.SetRevisionAuthor("Lin")
	start := time.Now().UTC().Truncate(time.Second)
	d.Body[0].(*Paragraph).SetText("New heading")
	out := savedDocument(t, d)
	if out.Body[0].(*Paragraph).Text() != "New heading" || !out.Settings.TrackChanges {
		t.Fatal("tracked edit or settings missing")
	}
	revs := out.Revisions()
	if len(revs) != 4 || revs[0].Kind != RevisionDelete || revs[0].Text != "Heading" ||
		revs[1].Kind != RevisionInsert || revs[1].Text != "New heading" {
		t.Fatalf("revisions: %+v", revs)
	}
	for _, r := range revs[:2] {
		if r.Author != "Lin" || r.Date.Before(start) || r.Date.After(time.Now()) || r.ID <= 2 {
			t.Fatalf("revision metadata: %+v", r)
		}
	}
	out.RejectAll()
	if reopened := savedDocument(t, out); reopened.Body[0].(*Paragraph).Text() != "Heading" {
		t.Fatal("rejecting tracked edit did not restore old text")
	}
}

func TestTrackedFormatting(t *testing.T) {
	d := New()
	p := &Paragraph{}
	p.SetText("word")
	d.InsertParagraph(0, p)
	d.SetTrackChanges(true)
	p.Inlines[0].(*Run).SetProps(RunProps{Bold: true})
	out := savedDocument(t, d)
	if rs := out.Revisions(); len(rs) != 1 || rs[0].Kind != RevisionFormat {
		t.Fatalf("format revisions: %+v", rs)
	}
	out.RejectAll()
	out = savedDocument(t, out)
	if len(out.Revisions()) != 0 || out.Body[0].(*Paragraph).Inlines[0].(*Run).Props.Bold {
		t.Fatal("original run format was not restored")
	}
}

func TestComments(t *testing.T) {
	d := New()
	for _, text := range []string{"first", "second"} {
		p := &Paragraph{}
		p.SetText(text)
		d.InsertParagraph(len(d.Body), p)
	}
	anchor := RangeRef{StartBlock: 0, StartInline: 0, EndBlock: 1, EndInline: 1}
	id := d.AddComment(anchor, "Li", "Please check\nboth paragraphs")
	if id < 0 {
		t.Fatal("valid anchor rejected")
	}
	out := savedDocument(t, d)
	if len(out.Comments) != 1 || out.Comments[0].Text != "Please check\nboth paragraphs" ||
		out.Comments[0].Author != "Li" || out.Comments[0].Anchor != anchor {
		t.Fatalf("comments: %+v", out.Comments)
	}
	out.DeleteComment(id)
	out = savedDocument(t, out)
	if len(out.Comments) != 0 {
		t.Fatal("comment survived deletion")
	}
	for _, p := range out.Body {
		if len(p.(*Paragraph).Inlines) != 1 {
			t.Fatal("anchor markup survived deletion")
		}
	}
}
