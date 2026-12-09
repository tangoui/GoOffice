package pptx

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestPresentationReviewRoundTrip(t *testing.T) {
	ctx := context.Background()
	deck := New()
	second := deck.AddSlide(deck.Layouts[4], 1)
	if err := deck.SetSection(0, "开场"); err != nil {
		t.Fatal(err)
	}
	if err := deck.SetSection(1, "总结"); err != nil {
		t.Fatal(err)
	}
	when := time.Date(2026, 12, 9, 11, 0, 0, 0, time.UTC)
	if err := second.AddComment("编辑者", "检查第二页", 500, 700, when); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "review.pptx")
	if err := deck.Save(ctx, out); err != nil {
		t.Fatal(err)
	}
	got, err := Open(ctx, out)
	if err != nil {
		t.Fatal(err)
	}
	sections := got.Sections()
	if len(sections) != 2 || sections[0].Name != "开场" || sections[1].First != 1 || sections[1].Name != "总结" {
		t.Fatalf("sections after reopen: %+v", sections)
	}
	comments, err := got.Slides[1].Comments()
	if err != nil || len(comments) != 1 || comments[0].Text != "检查第二页" ||
		comments[0].Author != "编辑者" || comments[0].X != 500 || comments[0].Y != 700 || !comments[0].Date.Equal(when) {
		t.Fatalf("comments after reopen: %+v, %v", comments, err)
	}
}

func TestCompareDeckIncludesNotesAndAddedSlides(t *testing.T) {
	before, after := New(), New()
	after.Slides[0].Notes = "新备注"
	after.AddSlide(after.Layouts[4], 1)
	changes := Compare(before, after)
	if len(changes) != 2 || changes[0].Kind != ChangedSlide || changes[1].Kind != AddedSlide {
		t.Fatalf("changes: %+v", changes)
	}
}
