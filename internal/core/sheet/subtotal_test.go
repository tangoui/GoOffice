package sheet

import (
	"path/filepath"
	"testing"
)

func TestSubtotalRoundTripAndRemoval(t *testing.T) {
	w := NewWorkbook()
	defer w.Close()
	name := w.ActiveSheet().Name()
	mustDo(t, w, SetCells{Sheet: name, Cells: [][]Cell{
		{literal("Region"), literal("Total")}, {literal("North"), numeric(4)}, {literal("North"), numeric(7)}, {literal("South"), numeric(6)},
	}}, SetSubtotals{Sheet: name, Range: rectangle(0, 0, 3, 1), GroupBy: 0, Columns: []int{1},
		Function: "sum", Below: true, PageBreaks: true, Label: " Total"})
	if err := w.Recalc(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "subtotals.xlsx")
	if err := w.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	copy, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer copy.Close()
	s := copy.ActiveSheet()
	if cell := s.Cell(3, 1); cell.Formula != "SUBTOTAL(9,B2:B3)" || cell.Value.Num != 11 {
		t.Fatalf("first subtotal = %+v", cell)
	}
	if groups := s.OutlineGroups(true); len(groups) != 2 || groups[0].First != 1 || groups[0].Last != 2 {
		t.Fatalf("detail groups = %+v", groups)
	}
	mustDo(t, copy, SetSubtotals{Sheet: name, Remove: true})
	if s.Cell(3, 0) != literal("South") || len(s.OutlineGroups(true)) != 0 {
		t.Fatal("removal did not restore the detail rows")
	}
	if !copy.Undo() || s.Cell(3, 1).Formula != "SUBTOTAL(9,B2:B3)" {
		t.Fatal("undo did not recover the subtotal")
	}
}
