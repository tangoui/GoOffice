package engine_test

import (
	"context"
	"strings"
	"testing"

	"onepage-office/internal/core/pdf/engine"
)

func TestTextSimple(t *testing.T) {
	p, err := open(t, "simple").Text(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(p.Runes), "This is page 1 of the GoOffice PDF fixture.") || len(p.Boxes) != len(p.Runes) {
		t.Fatalf("text %q has %d boxes", string(p.Runes), len(p.Boxes))
	}
}

func TestTextCJK(t *testing.T) {
	doc := open(t, "cjk")
	ctx := context.Background()
	p, err := doc.Text(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	if string(p.Runes) != "你好世界，中文测试" || len(p.Boxes) != len(p.Runes) {
		t.Fatalf("text %q has %d boxes", string(p.Runes), len(p.Boxes))
	}
	for i, b := range p.Boxes {
		if b.Max.X <= b.Min.X {
			t.Errorf("rune %d has box %+v", i, b)
		}
	}
	hits, err := doc.Search(ctx, "中文", engine.SearchOpt{})
	if err != nil || len(hits) != 1 || hits[0].Start != 5 || hits[0].End != 7 || len(hits[0].Rects) != 1 {
		t.Fatalf("search = %+v, %v", hits, err)
	}
}

func TestRangeAtAndRects(t *testing.T) {
	p, err := open(t, "simple").Text(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}
	first, last := p.Boxes[8], p.Boxes[11]
	center := func(r engine.Rect) engine.Point {
		return engine.Point{X: (r.Min.X + r.Max.X) / 2, Y: (r.Min.Y + r.Max.Y) / 2}
	}
	start, end := p.RangeAt(center(last), center(first))
	if start != 8 || end != 12 || string(p.Runes[start:end]) != "page" {
		t.Fatalf("selection = [%d,%d)", start, end)
	}
	rects := p.Rects(start, end)
	if len(rects) != 1 {
		t.Fatalf("selection has %d rectangles", len(rects))
	}
	for _, b := range p.Boxes[start:end] {
		r := rects[0]
		if r.Min.X > b.Min.X || r.Min.Y > b.Min.Y || r.Max.X < b.Max.X || r.Max.Y < b.Max.Y {
			t.Errorf("selection rectangle %+v excludes %+v", r, b)
		}
	}
}

func TestSearch(t *testing.T) {
	doc := open(t, "simple")
	for _, tc := range []struct {
		query string
		opt   engine.SearchOpt
		count int
	}{
		{"PAGE", engine.SearchOpt{}, 3},
		{"page", engine.SearchOpt{WholeWord: true}, 3},
		{"PAGE", engine.SearchOpt{MatchCase: true}, 0},
		{"pag", engine.SearchOpt{WholeWord: true}, 0},
	} {
		got, err := doc.Search(context.Background(), tc.query, tc.opt)
		if err != nil || len(got) != tc.count {
			t.Fatalf("search %q %+v = %+v, %v", tc.query, tc.opt, got, err)
		}
		for i, h := range got {
			if h.Page != i || h.Start != 8 || h.End != 12 || len(h.Rects) != 1 {
				t.Errorf("hit = %+v", h)
			}
		}
	}
}

func TestRectsOnRotatedPage(t *testing.T) {
	p, err := open(t, "rotated").Text(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if got := p.Rects(8, 12); len(got) != 1 {
		t.Errorf("rectangles for one word on a rotated page = %+v", got)
	}
}
