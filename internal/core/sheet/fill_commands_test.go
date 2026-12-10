package sheet

import "testing"

func TestFillBlankAndEditCellText(t *testing.T) {
	book := NewWorkbook()
	defer book.Close()
	mustDo(t, book, SetCells{Sheet: "Sheet1", Cells: [][]Cell{{literal("north")}, {}, {literal("east")}}})
	area := rectangle(0, 0, 2, 0)
	mustDo(t, book, FillBlankCells{Sheet: "Sheet1", Range: area, Value: literal("west")},
		InsertCellText{Sheet: "Sheet1", Range: area, Text: "Region: ", Position: 0})
	ws := book.ActiveSheet()
	if ws.Cell(1, 0).Value.Str != "Region: west" || ws.Cell(2, 0).Value.Str != "Region: east" {
		t.Fatal("fill or text insertion did not update the selection")
	}
	if !book.Undo() || ws.Cell(1, 0).Value.Kind != Empty {
		t.Fatal("undo did not restore the original data")
	}
}
