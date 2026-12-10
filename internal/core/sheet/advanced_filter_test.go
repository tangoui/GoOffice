package sheet

import "testing"

func TestAdvancedFilterCriteriaAndRoundTrip(t *testing.T) {
	book := NewWorkbook()
	defer book.Close()
	mustDo(t, book, SetCells{Sheet: "Sheet1", Cells: [][]Cell{
		{literal("Region"), literal("Sales"), {}, literal("Region"), literal("Sales")},
		{literal("North"), numeric(4), {}, literal("North"), literal(">=10")},
		{literal("North"), numeric(12), {}, literal("S*")},
		{literal("South"), numeric(5)},
		{literal("West"), numeric(25)},
	}}, SetAxisHidden{Sheet: "Sheet1", Row: true, First: 4, Last: 4, Hidden: true})
	filter := AdvancedFilter{Sheet: "Sheet1", Source: rectangle(0, 0, 4, 1), Criteria: rectangle(0, 3, 2, 4)}
	mustDo(t, book, filter)
	copy := reopenAdvancedWorkbook(t, book)
	ws := copy.ActiveSheet()
	if ws.RowVisible(1) || !ws.RowVisible(2) || !ws.RowVisible(3) || ws.RowVisible(4) {
		t.Fatal("advanced filter did not apply OR-of-AND criteria")
	}
	mustDo(t, copy, ResetFilterCriteria{Sheet: ws.Name()})
	if !ws.RowVisible(1) || ws.RowVisible(4) {
		t.Fatal("clearing advanced filter changed manually hidden rows")
	}
	filter.CopyTo = &Ref{Col: 6}
	mustDo(t, copy, filter)
	if ws.Cell(1, 6) != literal("North") || ws.Cell(1, 7) != numeric(12) || ws.Cell(2, 6) != literal("South") {
		t.Fatal("copy did not extract matched rows")
	}
}
