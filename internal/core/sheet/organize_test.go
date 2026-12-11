package sheet

import (
	"testing"
)

func TestRemoveDuplicates(t *testing.T) {
	book := NewWorkbook()
	defer book.Close()
	ws := book.ActiveSheet()
	rows := [][]Cell{
		{organizeText("Region"), organizeText("Quarter"), organizeNumber(0)},
		{organizeText("North"), organizeText("Q1"), organizeNumber(12)},
		{organizeText("north"), organizeText("Q1"), organizeNumber(90)},
		{organizeText("North"), organizeText("Q2"), organizeNumber(4)},
	}
	if err := book.Do(SetCells{Sheet: ws.Name(), Cells: rows}, SetCells{
		Sheet: ws.Name(), At: Ref{Row: 2, Col: 4}, Cells: [][]Cell{{organizeText("outside")}},
	}); err != nil {
		t.Fatal(err)
	}
	removed, err := book.RemoveDuplicates(ws.Name(), rectangle(0, 0, 3, 2), []int{0, 1}, true)
	if err != nil || removed != 1 {
		t.Fatalf("removed %d, error %v", removed, err)
	}
	if ws.Cell(2, 2).Value.Num != 4 || ws.Cell(3, 2).Value.Kind != Empty || ws.Cell(2, 4).Value.Str != "outside" {
		t.Fatal("duplicates did not compact just the selected data")
	}
	if !book.Undo() || ws.Cell(2, 2).Value.Num != 90 || !book.Redo() || ws.Cell(2, 2).Value.Num != 4 {
		t.Fatal("remove duplicates undo/redo")
	}
}

func TestSparklinesRoundTrip(t *testing.T) {
	book := NewWorkbook()
	defer book.Close()
	name := book.ActiveSheet().Name()
	for col, kind := range []SparklineKind{SparklineLine, SparklineColumn, SparklineWinLoss} {
		if err := book.Do(InsertSparkline{Sheet: name, Sparkline: Sparkline{
			At: Ref{Row: 2, Col: col}, Source: rectangle(0, 0, 0, 2), Kind: kind,
		}}); err != nil {
			t.Fatal(err)
		}
	}
	if !book.Undo() || len(book.ActiveSheet().Sparklines()) != 2 || !book.Redo() {
		t.Fatal("sparkline undo/redo")
	}
	got := reopenAdvancedWorkbook(t, book).ActiveSheet().Sparklines()
	if len(got) != 3 || got[0].Kind != SparklineLine || got[1].Kind != SparklineColumn || got[2].Kind != SparklineWinLoss ||
		got[1].Source.End.Col != 2 || got[2].At.Col != 2 {
		t.Fatalf("sparklines = %+v", got)
	}
}

func TestSlicerFiltersPivot(t *testing.T) {
	book := NewWorkbook()
	defer book.Close()
	name := book.ActiveSheet().Name()
	rows := [][]Cell{
		{organizeText("Region"), organizeText("Amount")},
		{organizeText("North"), organizeNumber(12)},
		{organizeText("South"), organizeNumber(90)},
	}
	if err := book.Do(SetCells{Sheet: name, Cells: rows}, InsertPivotTable{
		SourceSheet: name, Source: rectangle(0, 0, 2, 1), TargetSheet: name,
		At: Ref{Col: 3}, Name: "SalesPivot", Row: "Region", Value: "Amount",
	}); err != nil {
		t.Fatal(err)
	}
	if err := book.Do(InsertSlicer{Sheet: name, At: Ref{Col: 7}, TargetSheet: name, Target: "SalesPivot", Field: "Region"}); err != nil {
		t.Fatal(err)
	}
	book2 := reopenAdvancedWorkbook(t, book)
	options := book2.Slicers(name)
	if len(options) != 1 || options[0].Target != "SalesPivot" || options[0].Field != "Region" {
		t.Fatalf("slicers = %+v", options)
	}
	if err := book2.Do(FilterSlicer{Slicer: options[0], Values: []Value{rows[1][0].Value}}); err != nil {
		t.Fatal(err)
	}
	if got := book2.ActiveSheet().Cell(2, 4).Value.Num; got != 12 {
		t.Fatalf("filtered total = %v", got)
	}
	book3 := reopenAdvancedWorkbook(t, book2)
	after := book3.Slicers(name)
	if len(after) != 1 || len(after[0].Selected) != 1 || after[0].Selected[0].Str != "North" {
		t.Fatalf("selection after reload = %+v", after)
	}
	if err := book3.Do(FilterSlicer{Slicer: after[0]}); err != nil {
		t.Fatal(err)
	}
	if got := book3.ActiveSheet().Cell(3, 4).Value.Num; got != 102 {
		t.Fatalf("unfiltered total = %v", got)
	}
}

func TestSlicerTargetsWithoutTablesKeepsWorksheetUnloaded(t *testing.T) {
	blank := NewWorkbook()
	defer blank.Close()
	book := reopenAdvancedWorkbook(t, blank)
	part := book.ActiveSheet().part
	if _, loaded := book.file.Sheet.Load(part); loaded {
		t.Fatal("worksheet already loaded")
	}
	if got := book.SlicerTargets(); len(got) != 0 {
		t.Fatalf("slicer targets = %+v", got)
	}
	if _, loaded := book.file.Sheet.Load(part); loaded {
		t.Fatal("slicer lookup decoded a worksheet with no tables")
	}
}

func TestSlicerFiltersTable(t *testing.T) {
	book := NewWorkbook()
	t.Cleanup(func() { book.Close() })
	name := book.ActiveSheet().Name()
	region := rectangle(0, 0, 2, 0)
	rows := [][]Cell{{organizeText("Region")}, {organizeText("North")}, {organizeText("South")}}
	if err := book.Do(SetCells{Sheet: name, Cells: rows}, InsertTable{Sheet: name, Range: region}); err != nil {
		t.Fatal(err)
	}
	targets := book.SlicerTargets()
	if len(targets) != 1 {
		t.Fatalf("targets = %+v", targets)
	}
	if err := book.Do(InsertSlicer{Sheet: name, At: Ref{Col: 3}, TargetSheet: name, Target: targets[0].Name, Field: "Region"}); err != nil {
		t.Fatal(err)
	}
	slicers := book.Slicers(name)
	if len(slicers) != 1 {
		t.Fatalf("slicers = %+v", slicers)
	}
	if err := book.Do(FilterSlicer{Slicer: slicers[0], Values: []Value{rows[1][0].Value}}); err != nil {
		t.Fatal(err)
	}
	reopened := reopenAdvancedWorkbook(t, book)
	ws := reopened.ActiveSheet()
	if !ws.RowVisible(1) || ws.RowVisible(2) {
		t.Fatal("table rows did not retain filter state")
	}
	if err := reopened.Do(FilterSlicer{Slicer: reopened.Slicers(name)[0]}); err != nil || !ws.RowVisible(2) {
		t.Fatalf("table filter did not clear: %v", err)
	}
}

func organizeText(s string) Cell    { return Cell{Value: Value{Kind: String, Str: s}} }
func organizeNumber(n float64) Cell { return Cell{Value: Value{Kind: Number, Num: n}} }
