package docx

import (
	"path/filepath"
	"testing"
)

func TestCaptionRoundTrip(t *testing.T) {
	d := New()
	first := d.NewCaption("图", "概览")
	d.ReplaceBlocks(0, len(d.Body), []Block{&Paragraph{Inlines: first}})
	second := d.NewCaption("图", "设置")
	d.ReplaceBlocks(1, 1, []Block{&Paragraph{Inlines: second}})
	path := filepath.Join(t.TempDir(), "captions.docx")
	if err := d.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	out, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	caps := out.Captions()
	if len(caps) != 2 || caps[0].Text != "图 1 概览" || caps[1].Text != "图 2 设置" || caps[0].Bookmark == caps[1].Bookmark {
		t.Fatalf("captions = %+v", caps)
	}
}
