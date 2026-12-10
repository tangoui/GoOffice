package pptx

import (
	"path/filepath"
	"testing"
	"time"
)

func TestRibbonDeleteComment(t *testing.T) {
	p := New()
	slide := p.Slides[0]
	for _, text := range []string{"first", "second", "third"} {
		if err := slide.AddComment("Editor", text, 10, 10, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	if err := slide.DeleteComment(1); err != nil {
		t.Fatal(err)
	}
	if err := slide.DeleteComment(2); err == nil {
		t.Fatal("deletion accepted an invalid index")
	}
	path := filepath.Join(t.TempDir(), "comments.pptx")
	if err := p.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	comments, err := reopened.Slides[0].Comments()
	if err != nil || len(comments) != 2 || comments[0].Text != "first" || comments[1].Text != "third" {
		t.Fatalf("remaining comments %+v: %v", comments, err)
	}
}
