package engine

import (
	"context"
	"reflect"
	"testing"
)

func TestFindRedactPatterns(t *testing.T) {
	line := "例：账目[甲]，13800138000，12345678901，1,200.50 万元，8亿元"
	page := PageText{Runes: []rune(line)}
	for i := range page.Runes {
		page.Boxes = append(page.Boxes, Rect{Point{float64(i), 10}, Point{float64(i + 1), 11}})
	}
	hits, err := FindRedactions(t.Context(), 1, func(_ context.Context, index int) (PageText, error) {
		if index != 0 {
			t.Fatalf("unexpected page %d", index)
		}
		return page, nil
	}, RedactQuery{Keyword: " 账目[甲] ", Phone: true, Amount: true})
	if err != nil {
		t.Fatal(err)
	}
	var matched []string
	for _, hit := range hits {
		matched = append(matched, string(page.Runes[hit.Start:hit.End]))
		if hit.Page != 0 || len(hit.Rects) != 1 || hit.Rects[0].Min.X != float64(hit.Start) || hit.Rects[0].Max.X != float64(hit.End) {
			t.Errorf("wrong bounds for match: %+v", hit)
		}
	}
	if want := []string{"账目[甲]", "13800138000", "1,200.50 万元", "8亿元"}; !reflect.DeepEqual(matched, want) {
		t.Fatalf("matches = %q, want %q", matched, want)
	}
}
