package sheetview

import (
	"slices"
	"testing"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
)

func TestSelectionExpandsMerges(t *testing.T) {
	book := testWorkbook(t)
	applyLayoutOps(t, book,
		sheet.Merge{Sheet: "Sheet1", Rng: cells(0, 1, 1, 2)},
		sheet.Merge{Sheet: "Sheet1", Rng: cells(1, 0, 2, 0)},
	)
	ws := book.ActiveSheet()
	var selected Selection
	selected.Select(ws, 0, 0, Cell, false, false)
	selected.Select(ws, 0, 1, Cell, true, false)
	if got := selected.Primary(); got != cells(0, 0, 2, 2) {
		t.Fatalf("expanded range = %+v", got)
	}
	selected.Select(ws, 5, 5, Cell, false, true)
	if !slices.Equal(selected.Ranges(), []sheet.Range{cells(0, 0, 2, 2), cells(5, 5, 5, 5)}) {
		t.Fatalf("multiple ranges = %+v", selected.Ranges())
	}
}

func TestFreezeHiddenNavigation(t *testing.T) {
	book := testWorkbook(t)
	applyLayoutOps(t, book,
		sheet.SetFreeze{Sheet: "Sheet1", Rows: 2, Cols: 1},
		sheet.SetHidden{Sheet: "Sheet1", IsRow: true, Index: 1, Hidden: true},
		sheet.SetHidden{Sheet: "Sheet1", Index: 1, Hidden: true},
	)
	ws := book.ActiveSheet()
	var selected Selection
	selected.Select(ws, 0, 0, Cell, false, false)
	selected.Move(ws, 1, 0, false, false)
	selected.Move(ws, 0, 1, false, false)
	if got := selected.Active(); got.Row != 2 || got.Col != 2 {
		t.Fatalf("navigation stopped at %+v", got)
	}
}

func TestCtrlArrowJumps(t *testing.T) {
	book := testWorkbook(t)
	applyLayoutOps(t, book,
		sheet.SetCells{Sheet: "Sheet1", At: sheet.Ref{}, Cells: [][]sheet.Cell{{
			{Value: sheet.Value{Kind: sheet.Number, Num: 1}},
			{Value: sheet.Value{Kind: sheet.Number, Num: 2}},
		}}},
		sheet.SetCells{Sheet: "Sheet1", At: sheet.Ref{Col: 5}, Cells: [][]sheet.Cell{{{Formula: "1+2"}}}},
	)
	var selected Selection
	for _, col := range []int{1, 5, sheet.MaxCols - 1} {
		selected.Move(book.ActiveSheet(), 0, 1, false, true)
		if got := selected.Active().Col; got != col {
			t.Fatalf("jump stopped at column %d, want %d", got, col)
		}
	}
}

func TestAggStatus(t *testing.T) {
	previous := i18n.Locale()
	t.Cleanup(func() { i18n.SetLocale(previous) })
	i18n.SetLocale("zh-CN")
	book := testWorkbook(t)
	applyLayoutOps(t, book, sheet.SetCells{Sheet: "Sheet1", At: sheet.Ref{}, Cells: [][]sheet.Cell{{
		{Value: sheet.Value{Kind: sheet.Number, Num: 1500}},
		{Value: sheet.Value{Kind: sheet.Number, Num: 2000}},
		{Value: sheet.Value{Kind: sheet.String, Str: "区域"}},
	}}})
	ws := book.ActiveSheet()
	var selected Selection
	selected.Select(ws, 0, 0, Cell, false, false)
	selected.Select(ws, 0, 1, Cell, true, false)
	selected.Select(ws, 0, 1, Cell, false, true)
	selected.Select(ws, 0, 2, Cell, true, false)
	if got := selected.Aggregate(ws).Status(); got != "求和=3,500　平均值=1,750　计数=3" {
		t.Fatalf("status = %q", got)
	}
}

func cells(r1, c1, r2, c2 int) sheet.Range {
	return sheet.Range{Start: sheet.Ref{Row: r1, Col: c1}, End: sheet.Ref{Row: r2, Col: c2}}
}
