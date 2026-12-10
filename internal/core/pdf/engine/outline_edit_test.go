package engine_test

import (
	"math"
	"path/filepath"
	"testing"

	"onepage-office/internal/core/pdf/engine"
)

func TestPDFOutlineTreePositionRoundTrip(t *testing.T) {
	ctx := t.Context()
	doc := open(t, "outline")
	working := doc
	defer func() {
		if working != doc {
			working.Close()
		}
	}()
	for _, edit := range []engine.BookmarkEdit{
		{Operation: "add", Title: "Other chapter", Page: 0},
		{Operation: "child", Path: []int{0}, Title: "Added child", Page: 1, Position: engine.Point{X: 63, Y: 241}},
		{Operation: "up", Path: []int{0, 1}},
		{Operation: "promote", Path: []int{0, 0}},
		{Operation: "down", Path: []int{1}},
		{Operation: "demote", Path: []int{2}},
		{Operation: "rename", Path: []int{1, 0}, Title: "Moved child"},
		{Operation: "position", Path: []int{1, 0}, Page: 1, Position: engine.Point{X: 41, Y: 177}},
		{Operation: "delete", Path: []int{0, 0}},
	} {
		data, err := engine.EditPDFBookmark(ctx, working, edit)
		if err != nil {
			t.Fatalf("%s: %v", edit.Operation, err)
		}
		next, err := engine.OpenDerived(ctx, working, data)
		if err != nil {
			t.Fatal(err)
		}
		if working != doc {
			working.Close()
		}
		working = next
	}
	out := filepath.Join(t.TempDir(), "outline.pdf")
	if err := working.Save(ctx, out); err != nil {
		t.Fatal(err)
	}
	reopened, err := testEngine.Open(ctx, out, "")
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	tree := reopened.Outline()
	if len(tree) != 2 || len(tree[0].Children) != 0 || len(tree[1].Children) != 1 {
		t.Fatalf("outline = %+v", tree)
	}
	child := tree[1].Children[0]
	if child.Title != "Moved child" || child.Page != 1 || math.Abs(child.X-41) > .01 || math.Abs(child.Y-177) > .01 {
		t.Fatalf("moved bookmark = %+v", child)
	}
}
