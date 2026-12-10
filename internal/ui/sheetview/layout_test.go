package sheetview

import (
	"testing"

	"github.com/tangoui/tango/ui/geom"

	"onepage-office/internal/core/sheet"
)

func TestLayoutDefaultSizes(t *testing.T) {
	b := testWorkbook(t)
	grid := Layout(b.ActiveSheet(), geom.Size{W: 400, H: 150}, 100)
	if got := grid.RectOf(0, 0); got != geom.R(42, 25, 84, 25) {
		t.Fatalf("first cell = %+v", got)
	}
	grid = Layout(b.ActiveSheet(), geom.Size{W: 400, H: 150}, 200)
	if got := grid.RectOf(0, 0); got != geom.R(84, 50, 168, 50) {
		t.Fatalf("first cell at 200%% = %+v", got)
	}
	applyLayoutOps(t, b, sheet.SetColWidth{Sheet: "Sheet1", Col: 0, Width: 10}, sheet.SetRowHeight{Sheet: "Sheet1", Row: 0, Height: 24})
	grid = Layout(b.ActiveSheet(), geom.Size{W: 400, H: 150}, 100)
	if got := grid.RectOf(0, 0); got != geom.R(42, 25, 95, 32) {
		t.Fatalf("first resized cell = %+v", got)
	}
}

func TestCellAtAreas(t *testing.T) {
	b := testWorkbook(t)
	applyLayoutOps(t, b, sheet.Merge{Sheet: "Sheet1", Rng: sheet.Range{End: sheet.Ref{Row: 1, Col: 1}}})
	grid := Layout(b.ActiveSheet(), geom.Size{W: 400, H: 150}, 100)
	grid = grid.WithFillHandle(sheet.Range{End: sheet.Ref{Row: 1, Col: 1}})
	if got := grid.RectOf(1, 1); got != geom.R(42, 25, 168, 50) {
		t.Fatalf("merged rectangle = %+v", got)
	}
	tests := []struct {
		point    geom.Point
		row, col int
		area     Area
	}{
		{geom.Pt(10, 10), -1, -1, Corner},
		{geom.Pt(60, 10), -1, 0, ColHeader},
		{geom.Pt(10, 40), 0, -1, RowHeader},
		{geom.Pt(125, 10), -1, 0, ColResize},
		{geom.Pt(128, 10), -1, 0, ColResize},
		{geom.Pt(10, 51), 0, -1, RowResize},
		{geom.Pt(145, 60), 1, 1, Cell},
		{geom.Pt(210, 75), 1, 1, FillHandle},
		{geom.Pt(400, 20), -1, -1, Outside},
	}
	for _, tt := range tests {
		r, c, area := grid.CellAt(tt.point)
		if r != tt.row || c != tt.col || area != tt.area {
			t.Errorf("CellAt(%+v) = (%d, %d, %v), want (%d, %d, %v)", tt.point, r, c, area, tt.row, tt.col, tt.area)
		}
	}
}

func TestFrozenLayout(t *testing.T) {
	b := testWorkbook(t)
	applyLayoutOps(t, b, sheet.SetFreeze{Sheet: "Sheet1", Rows: 2, Cols: 1})
	view := View{ScrollRow: 4, ScrollCol: 3, OffsetX: 14, OffsetY: 5}
	g := view.Layout(b.ActiveSheet(), geom.Size{W: 500, H: 180}, 100)
	if got := g.RectOf(1, 0); got != geom.R(42, 50, 84, 25) {
		t.Fatalf("frozen cell = %+v", got)
	}
	if got := g.RectOf(4, 3); got != geom.R(126, 75, 70, 20) {
		t.Fatalf("scrolling cell = %+v", got)
	}
	if r, c, area := g.CellAt(geom.Pt(125, 74)); r != 1 || c != 0 || area != Cell {
		t.Fatalf("hit beside frozen boundary = %d, %d, %v", r, c, area)
	}
}

func TestHiddenSkipped(t *testing.T) {
	b := testWorkbook(t)
	applyLayoutOps(t, b,
		sheet.SetHidden{Sheet: "Sheet1", IsRow: true, Index: 0, Hidden: true},
		sheet.SetHidden{Sheet: "Sheet1", Index: 1, Hidden: true},
		sheet.Merge{Sheet: "Sheet1", Rng: sheet.Range{End: sheet.Ref{Row: 2, Col: 2}}},
	)
	g := Layout(b.ActiveSheet(), geom.Size{W: 400, H: 150}, 100)
	if g.Rows()[0].Index != 1 || g.Cols()[1].Index != 2 {
		t.Fatalf("visible axes = %+v / %+v", g.Rows(), g.Cols())
	}
	if got := g.RectOf(0, 0); got != geom.R(42, 25, 168, 50) {
		t.Fatalf("visible portion of merge = %+v", got)
	}
	if r, c, area := g.CellAt(geom.Pt(130, 30)); r != 1 || c != 2 || area != Cell {
		t.Fatalf("hit near hidden axes = %d, %d, %v", r, c, area)
	}
}

func testWorkbook(t *testing.T) *sheet.Workbook {
	t.Helper()
	book := sheet.NewWorkbook()
	t.Cleanup(func() { _ = book.Close() })
	return book
}

func applyLayoutOps(t *testing.T, b *sheet.Workbook, ops ...sheet.Op) {
	t.Helper()
	if err := b.Do(ops...); err != nil {
		t.Fatal(err)
	}
}

func TestScrollToClampsToFrozenPane(t *testing.T) {
	s := testWorkbook(t).ActiveSheet()
	var v View
	v.FrozenRows, v.FrozenCols = 2, 1
	v.OffsetY, v.OffsetX = 5, 5
	v.ScrollTo(true, 0)
	v.ScrollTo(false, sheet.MaxCols+10)
	if v.ScrollRow != 2 || v.OffsetY != 0 || v.ScrollCol != sheet.MaxCols-1 || v.OffsetX != 0 {
		t.Fatalf("view = %+v", v)
	}
	g := v.Layout(s, geom.Size{W: 400, H: 300}, 100)
	if g.Scrolled(true) == 0 || g.Scrolled(false) == 0 {
		t.Fatalf("scrolled rows=%d cols=%d", g.Scrolled(true), g.Scrolled(false))
	}
}
