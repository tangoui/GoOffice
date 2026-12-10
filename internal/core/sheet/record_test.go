package sheet

import "testing"

func TestDataRecordLookupAndEdit(t *testing.T) {
	w := NewWorkbook()
	defer w.Close()
	name := w.ActiveSheet().Name()
	mustDo(t, w, SetCells{Sheet: name, Cells: [][]Cell{
		{literal("Name"), literal("Qty")}, {literal("Apple"), numeric(4)}, {literal("Pear"), numeric(6)},
	}})
	s := w.ActiveSheet()
	found := s.FindRecord(rectangle(0, 0, 2, 1), 0, 0, 1, "PEA")
	if found != 2 {
		t.Fatalf("find returned row %d", found)
	}
	mustDo(t, w, SetDataRecord{Sheet: name, Row: found, Fields: map[int]Cell{1: numeric(7)}})
	if s.Cell(2, 0) != literal("Pear") || s.Cell(2, 1) != numeric(7) {
		t.Fatal("record edit did not preserve unedited fields")
	}
	if !w.Undo() || s.Cell(2, 1) != numeric(6) {
		t.Fatal("record edit was not undoable")
	}
}
