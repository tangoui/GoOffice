package sheet

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"onepage-office/internal/core/sheet/formula"
)

func TestRecalcChain(t *testing.T) {
	w := NewWorkbook()
	defer w.Close()
	mustDo(t, w, SetCells{Sheet: "Sheet1", Cells: [][]Cell{
		{numeric(1), {Formula: "A1*2"}, {Formula: "B1+1"}, {Formula: "40+2"}},
	}})
	if err := w.Recalc(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	mustDo(t, w, SetCells{Sheet: "Sheet1", Cells: [][]Cell{{numeric(5)}}})
	if err := w.Recalc(t.Context(), []Ref{{Sheet: "Sheet1"}}); err != nil {
		t.Fatal(err)
	}
	if got := w.Sheet("Sheet1").Cell(0, 2).Value; got != (Value{Kind: Number, Num: 11}) {
		t.Errorf("C1 = %+v, want 11", got)
	}
	if w.calc.evaluated != 2 {
		t.Errorf("evaluated %d formulas, want 2", w.calc.evaluated)
	}
}

func TestCircular(t *testing.T) {
	w := NewWorkbook()
	defer w.Close()
	mustDo(t, w, SetCells{Sheet: "Sheet1", Cells: [][]Cell{
		{{Formula: "B1"}, {Formula: "A1"}, {Formula: "A1+1"}},
	}})
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if err := w.Recalc(ctx, nil); err != nil {
		t.Fatal(err)
	}
	for c := range 3 {
		got := w.Sheet("Sheet1").Cell(0, c).Value
		if got != (Value{Kind: Error, Str: "#REF!"}) {
			t.Errorf("column %d: %+v", c, got)
		}
	}
	want := []Ref{{Sheet: "Sheet1"}, {Sheet: "Sheet1", Col: 1}}
	if got := w.CircularRefs(); !slices.Equal(got, want) {
		t.Errorf("cycle = %+v, want %+v", got, want)
	}
}

func TestCrossSheet(t *testing.T) {
	w := NewWorkbook()
	defer w.Close()
	mustDo(t, w, AddSheet{Name: "表 2"},
		SetCells{Sheet: "Sheet1", At: Ref{Row: 2}, Cells: [][]Cell{{numeric(5)}}},
		SetCells{Sheet: "表 2", Cells: [][]Cell{{{Formula: "SUM(sheet1!A1:A4)"}}}},
	)
	if err := w.Recalc(t.Context(), []Ref{{Sheet: "Sheet1", Row: 2}}); err != nil {
		t.Fatal(err)
	}
	if got := w.Sheet("表 2").Cell(0, 0).Value; got != (Value{Kind: Number, Num: 5}) {
		t.Errorf("cross-sheet result = %+v", got)
	}
}

func TestFunctionsList(t *testing.T) {
	w := NewWorkbook()
	defer w.Close()
	documented := make(map[string]formula.FuncInfo)
	for _, fn := range formula.Functions() {
		documented[fn.Name] = fn
	}
	mustDo(t, w, SetCells{Sheet: "Sheet1", Cells: [][]Cell{{numeric(1), numeric(2)}, {numeric(3), numeric(4)}}})
	for _, tc := range []struct {
		name, text string
		result     float64
	}{
		{"SUM", "SUM(A1:B2)", 10}, {"AVERAGE", "AVERAGE(A1:B2)", 2.5}, {"IF", "IF(A1=1,5,6)", 5},
		{"VLOOKUP", "VLOOKUP(3,A1:B2,2,FALSE)", 4}, {"XLOOKUP", "XLOOKUP(3,A1:A2,B1:B2)", 4},
	} {
		if _, ok := documented[tc.name]; !ok {
			t.Errorf("missing function %s", tc.name)
		}
		ref := Ref{Sheet: "Sheet1", Col: 4}
		mustDo(t, w, SetCells{Sheet: ref.Sheet, At: ref, Cells: [][]Cell{{{Formula: tc.text}}}})
		if err := w.Recalc(t.Context(), []Ref{ref}); err != nil {
			t.Fatal(err)
		}
		if got := w.Sheet(ref.Sheet).Cell(0, 4).Value; got != (Value{Kind: Number, Num: tc.result}) {
			t.Errorf("%s = %+v, want %v", tc.text, got, tc.result)
		}
	}
}

func mustDo(t testing.TB, w *Workbook, ops ...Op) {
	t.Helper()
	if err := w.Do(ops...); err != nil {
		t.Fatal(err)
	}
}

func numeric(n float64) Cell { return Cell{Value: Value{Kind: Number, Num: n}} }

func TestSaveRecalculatedValues(t *testing.T) {
	w := NewWorkbook()
	defer w.Close()
	mustDo(t, w, SetCells{Sheet: "Sheet1", Cells: [][]Cell{{
		numeric(3), {Formula: "A1*2"}, {Formula: "A1>2"}, {Formula: `"001"`},
		{Formula: "1/0"}, {Formula: "A1-1"}, {Value: Value{Kind: Error, Str: "#N/A"}},
	}}})
	if err := w.Recalc(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "calculated.xlsx")
	if err := w.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	copy, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer copy.Close()
	for col, want := range []Value{
		{Kind: Number, Num: 3}, {Kind: Number, Num: 6}, {Kind: Bool, Bool: true}, {Kind: String, Str: "001"},
		{Kind: Error, Str: "#DIV/0!"}, {Kind: Number, Num: 2}, {Kind: Error, Str: "#N/A"},
	} {
		if got := copy.ActiveSheet().Cell(0, col).Value; got != want {
			t.Errorf("reopened column %d = %+v, want %+v", col, got, want)
		}
	}
}
