package sheet

import (
	"context"
	"path/filepath"
	"testing"

	"onepage-office/internal/core/chart"
)

func TestWorksheetChartRoundTrip(t *testing.T) {
	w := NewWorkbook()
	t.Cleanup(func() { w.Close() })
	ctx := context.Background()
	src, _ := ParseRange("A1:B3")
	anchor, _ := ParseRef("D4")
	if err := w.Do(
		SetCells{Sheet: "Sheet1", Cells: [][]Cell{
			{{Value: Value{Kind: String, Str: "地区"}}, {Value: Value{Kind: String, Str: "销量"}}},
			{{Value: Value{Kind: String, Str: "北区"}}, {Value: Value{Kind: Number, Num: 32}}},
			{{Value: Value{Kind: String, Str: "南区"}}, {Value: Value{Kind: Number, Num: 45}}},
		}},
		AddChart{Sheet: "Sheet1", Anchor: anchor, Source: src, Kind: chart.Column},
	); err != nil {
		t.Fatal(err)
	}
	check := func(w *Workbook, kind chart.Kind, value float64) WorksheetChart {
		t.Helper()
		charts := w.Charts("Sheet1")
		if len(charts) != 1 {
			t.Fatalf("got %d charts", len(charts))
		}
		ch := charts[0]
		if ch.Anchor != anchor || ch.Model.Kind != kind || len(ch.Model.Series) != 1 ||
			ch.Model.Series[0].Categories[0] != "北区" || ch.Model.Series[0].Values[1] != value {
			t.Fatalf("chart model: %+v", ch)
		}
		return ch
	}
	check(w, chart.Column, 45)
	name := filepath.Join(t.TempDir(), "chart.xlsx")
	if err := w.Save(ctx, name); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(ctx, name)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { reopened.Close() })
	chartObject := check(reopened, chart.Column, 45)
	if err := reopened.Do(EditChart{Sheet: "Sheet1", ID: chartObject.ID, Source: src, Kind: chart.Line},
		SetCells{Sheet: "Sheet1", At: Ref{Row: 2, Col: 1}, Cells: [][]Cell{{{Value: Value{Kind: Number, Num: 72}}}}}); err != nil {
		t.Fatal(err)
	}
	check(reopened, chart.Line, 72)
	moved := Ref{Row: anchor.Row + 2, Col: anchor.Col + 1}
	if err := reopened.Do(MoveChart{Sheet: "Sheet1", ID: chartObject.ID, Anchor: moved}); err != nil {
		t.Fatal(err)
	}
	if reopened.Charts("Sheet1")[0].Anchor != moved {
		t.Fatal("chart did not move")
	}
	anchor = moved
	if err := reopened.Save(ctx, name); err != nil {
		t.Fatal(err)
	}
	final, err := Open(ctx, name)
	if err != nil {
		t.Fatal(err)
	}
	defer final.Close()
	check(final, chart.Line, 72)
}
