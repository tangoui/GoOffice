package sheet

import "testing"

func TestDynamicFunctions(t *testing.T) {
	tests := []struct {
		name, formula string
		want          [][]Cell
	}{
		{"FILTER", `FILTER({1,2;3,4;5,6},{TRUE;FALSE;TRUE})`, [][]Cell{{numeric(1), numeric(2)}, {numeric(5), numeric(6)}}},
		{"SORT", `SORT({3,33;1,11;2,22},1,1)`, [][]Cell{{numeric(1), numeric(11)}, {numeric(2), numeric(22)}, {numeric(3), numeric(33)}}},
		{"UNIQUE", `UNIQUE({1;2;1;3})`, [][]Cell{{numeric(1)}, {numeric(2)}, {numeric(3)}}},
		{"LET", `LET(x,5,SUM(x,1))`, [][]Cell{{numeric(6)}}},
		{"LAMBDA", `LAMBDA(number,number+1)(1)`, [][]Cell{{numeric(2)}}},
		{"XLOOKUP", `XLOOKUP(2,{1;2},{10,11;20,21})`, [][]Cell{{numeric(20), numeric(21)}}},
		{"SORTBY", `SORTBY({11;22;33},{3;2;1})`, [][]Cell{{numeric(33)}, {numeric(22)}, {numeric(11)}}},
		{"SEQUENCE", `SEQUENCE(2,3)`, [][]Cell{{numeric(1), numeric(2), numeric(3)}, {numeric(4), numeric(5), numeric(6)}}},
		{"XMATCH", `XMATCH("b",{"a","b","c"})`, [][]Cell{{numeric(2)}}},
		{"TRANSPOSE", `TRANSPOSE({1,2,3})`, [][]Cell{{numeric(1)}, {numeric(2)}, {numeric(3)}}},
		{"TAKE", `TAKE({1,2;3,4;5,6},2)`, [][]Cell{{numeric(1), numeric(2)}, {numeric(3), numeric(4)}}},
		{"DROP", `DROP({1,2;3,4;5,6},2)`, [][]Cell{{numeric(5), numeric(6)}}},
		{"HSTACK", `HSTACK({1;2},{3;4})`, [][]Cell{{numeric(1), numeric(3)}, {numeric(2), numeric(4)}}},
		{"VSTACK", `VSTACK({1,2},{3,4})`, [][]Cell{{numeric(1), numeric(2)}, {numeric(3), numeric(4)}}},
		{"TEXTSPLIT", `TEXTSPLIT("a,b,c",",")`, [][]Cell{{organizeText("a"), organizeText("b"), organizeText("c")}}},
		{"CHOOSECOLS", `CHOOSECOLS({1,2,3;4,5,6},1,3)`, [][]Cell{{numeric(1), numeric(3)}, {numeric(4), numeric(6)}}},
		{"CHOOSEROWS", `CHOOSEROWS({1,2;3,4;5,6},1,3)`, [][]Cell{{numeric(1), numeric(2)}, {numeric(5), numeric(6)}}},
		{"TOCOL", `TOCOL({1,2;3,4})`, [][]Cell{{numeric(1)}, {numeric(2)}, {numeric(3)}, {numeric(4)}}},
		{"TOROW", `TOROW({1,2;3,4})`, [][]Cell{{numeric(1), numeric(2), numeric(3), numeric(4)}}},
		{"MAP", `MAP({1;2;3},LAMBDA(n,n+1))`, [][]Cell{{numeric(2)}, {numeric(3)}, {numeric(4)}}},
		{"REDUCE", `REDUCE(0,{1;2;3},LAMBDA(a,b,a+b))`, [][]Cell{{numeric(6)}}},
		{"SCAN", `SCAN(0,{1;2;3},LAMBDA(a,b,a+b))`, [][]Cell{{numeric(1)}, {numeric(3)}, {numeric(6)}}},
		{"BYROW", `BYROW({1,2;3,4},LAMBDA(row,SUM(row)))`, [][]Cell{{numeric(3)}, {numeric(7)}}},
		{"BYCOL", `BYCOL({1,2;3,4},LAMBDA(column,SUM(column)))`, [][]Cell{{numeric(4), numeric(6)}}},
		{"MAKEARRAY", `MAKEARRAY(2,2,LAMBDA(r,c,r+c))`, [][]Cell{{numeric(2), numeric(3)}, {numeric(3), numeric(4)}}},
		{"EXPAND", `EXPAND({1,2;3,4},3,2,0)`, [][]Cell{{numeric(1), numeric(2)}, {numeric(3), numeric(4)}, {numeric(0), numeric(0)}}},
		{"WRAPROWS", `WRAPROWS({1,2,3,4},2)`, [][]Cell{{numeric(1), numeric(2)}, {numeric(3), numeric(4)}}},
		{"WRAPCOLS", `WRAPCOLS({1,2,3,4},2)`, [][]Cell{{numeric(1), numeric(3)}, {numeric(2), numeric(4)}}},
		{"TEXTBEFORE", `TEXTBEFORE("Mark D. Robinson"," ")`, [][]Cell{{organizeText("Mark")}}},
		{"TEXTAFTER", `TEXTAFTER("Mark D. Robinson"," ",-1)`, [][]Cell{{organizeText("Robinson")}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := NewWorkbook()
			t.Cleanup(func() { w.Close() })
			ws := w.ActiveSheet()
			mustDo(t, w, SetCells{Sheet: ws.Name(), Cells: [][]Cell{{{Formula: tt.formula}}}})
			if err := w.Recalc(t.Context(), nil); err != nil {
				t.Fatal(err)
			}
			for r, row := range tt.want {
				for c, expected := range row {
					if value := ws.Cell(r, c).Value; value != expected.Value {
						t.Errorf("cell %d,%d = %+v, want %+v", r, c, value, expected.Value)
					}
				}
			}
		})
	}
}

func TestSpillBlockedReferenceResizeAndRoundTrip(t *testing.T) {
	w := NewWorkbook()
	t.Cleanup(func() { w.Close() })
	ws := w.ActiveSheet()
	mustDo(t, w, SetCells{Sheet: ws.Name(), Cells: [][]Cell{{numeric(3), {Formula: "SEQUENCE(A1)"}, {Formula: "SUM(B1#)"}}, {{}, numeric(100)}}})
	if err := w.Recalc(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	if got := ws.Cell(0, 1).Value.Str; got != "#SPILL!" {
		t.Fatalf("blocked spill: %q", got)
	}
	mustDo(t, w, SetCells{Sheet: ws.Name(), At: Ref{Row: 1, Col: 1}, Cells: [][]Cell{{{}}}})
	if err := w.Recalc(t.Context(), []Ref{{Sheet: ws.Name(), Row: 1, Col: 1}}); err != nil {
		t.Fatal(err)
	}
	if got := ws.Cell(0, 2).Value.Num; got != 6 {
		t.Fatalf("SUM of spill: %v", got)
	}
	reopened := reopenAdvancedWorkbook(t, w)
	ws = reopened.ActiveSheet()
	if got := ws.Cell(2, 1).Value.Num; got != 3 {
		t.Fatalf("reopened spill: %v", got)
	}
	mustDo(t, reopened, SetCells{Sheet: ws.Name(), Cells: [][]Cell{{numeric(2)}}})
	if err := reopened.Recalc(t.Context(), []Ref{{Sheet: ws.Name()}}); err != nil {
		t.Fatal(err)
	}
	if ws.Cell(2, 1).Value.Kind != Empty || ws.Cell(0, 2).Value.Num != 3 {
		t.Fatal("spill did not shrink on recalculation")
	}
}
