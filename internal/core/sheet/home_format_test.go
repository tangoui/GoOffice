package sheet

import "testing"

func TestPercentConditionAndStandardWidthRoundTrip(t *testing.T) {
	w := NewWorkbook()
	defer w.Close()
	name := w.ActiveSheet().Name()
	cells := make([][]Cell, 10)
	for i := range cells {
		cells[i] = []Cell{{Value: Value{Kind: Number, Num: float64(i + 1)}}}
	}
	mustDo(t, w, SetCells{Sheet: name, Cells: cells},
		SetDefaultColumnWidth{Sheet: name, Width: 16.5},
		SetColWidth{Sheet: name, Col: 1, Width: 21},
		AddCondFmt{Sheet: name, Rng: rectangle(0, 0, 9, 0), Rule: CondRule{Kind: CondTop, N: 20, Percent: true}},
		AddCondFmt{Sheet: name, Rng: rectangle(0, 0, 9, 0), Rule: CondRule{Kind: CondBottom, N: 10, Percent: true}},
	)
	copy := reopenAdvancedWorkbook(t, w)
	ws := copy.ActiveSheet()
	if ws.ColWidth(0) != 16.5 || ws.ColWidth(1) != 21 {
		t.Fatalf("default and explicit widths after reopen = %v, %v", ws.ColWidth(0), ws.ColWidth(1))
	}
	for row := range cells {
		_, _, got := ws.CondStyle(row, 0)
		want := row == 0 || row >= 8
		if got != want {
			t.Fatalf("row %d conditional format = %v, want %v", row, got, want)
		}
	}
}
