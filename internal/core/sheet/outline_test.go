package sheet

import (
	"path/filepath"
	"testing"
)

func TestOutlineCollapseRoundTripAndUndo(t *testing.T) {
	w := NewWorkbook()
	defer w.Close()
	name := w.ActiveSheet().Name()
	mustDo(t, w, SetCells{Sheet: name, Cells: [][]Cell{{literal("Header")}, {numeric(1)}, {numeric(2)}, {literal("Total")}}},
		ModifyOutline{Sheet: name, Rows: true, First: 1, Last: 2, Mode: "group"},
		ModifyOutline{Sheet: name, First: 1, Last: 2, Mode: "group"},
		ModifyOutline{Sheet: name, Rows: true, First: 1, Last: 2, Mode: "collapse"},
		ModifyOutline{Sheet: name, First: 1, Last: 2, Mode: "collapse"})
	path := filepath.Join(t.TempDir(), "outline.xlsx")
	if err := w.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	copy, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer copy.Close()
	ws := copy.ActiveSheet()
	for _, row := range []bool{true, false} {
		groups := ws.OutlineGroups(row)
		if len(groups) != 1 || groups[0] != (OutlineGroup{First: 1, Last: 2, Level: 1, Summary: 3, Collapsed: true}) ||
			!ws.Hidden(row, 1) || !ws.Hidden(row, 2) || ws.Hidden(row, 3) {
			t.Fatalf("outline (rows=%v) = %+v", row, groups)
		}
		mustDo(t, copy, ModifyOutline{Sheet: name, Rows: row, First: 1, Last: 2, Mode: "expand"})
		if ws.Hidden(row, 1) || ws.OutlineGroups(row)[0].Collapsed {
			t.Fatal("expanding did not reveal details")
		}
		if !copy.Undo() || !ws.Hidden(row, 1) || !copy.Redo() || ws.Hidden(row, 1) {
			t.Fatal("outline recovery failed")
		}
		mustDo(t, copy, ModifyOutline{Sheet: name, Rows: row, First: 1, Last: 2, Mode: "ungroup"})
		if len(ws.OutlineGroups(row)) != 0 {
			t.Fatal("ungroup left outline geometry")
		}
	}
}
