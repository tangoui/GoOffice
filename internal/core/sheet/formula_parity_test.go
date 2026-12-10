package sheet

import "testing"

func TestCreateNamesFromSelectionAndCheckFormula(t *testing.T) {
	w := NewWorkbook()
	defer w.Close()
	name := w.ActiveSheet().Name()
	mustDo(t, w, SetCells{Sheet: name, Cells: [][]Cell{
		{literal("Net Sales"), literal("Costs")}, {numeric(8), numeric(4)}, {numeric(2), numeric(1)},
	}})
	mustDo(t, w, CreateNamesFromSelection{Sheet: name, Range: rectangle(0, 0, 2, 1), Top: true})
	copy := reopenAdvancedWorkbook(t, w)
	if defs := copy.DefinedNames(); len(defs) != 2 || defs[0].Name != "Net_Sales" || defs[0].Ref != "Sheet1!$A$2:$A$3" {
		t.Fatalf("names = %+v", defs)
	}
	mustDo(t, w, SetCells{Sheet: name, At: Ref{Col: 3}, Cells: [][]Cell{{{Formula: "SUM(A2:A3)"}}, {{Formula: "1/0"}}}})
	if err := w.Recalc(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	info, err := w.EvaluateFormula(name, Ref{Col: 3})
	if err != nil || info.Cell.Value.Num != 10 || len(info.Inputs) != 1 || info.Inputs[0].Address != "A2:A3" {
		t.Fatalf("evaluation = %+v, %v", info, err)
	}
	errors := w.ActiveSheet().FormulaErrors()
	if len(errors) != 1 || errors[0] != (Ref{Row: 1, Col: 3}) {
		t.Fatalf("formula errors = %v", errors)
	}
}

func TestManualCalculationModeAndWorksheetScope(t *testing.T) {
	w := NewWorkbook()
	defer w.Close()
	mustDo(t, w, AddSheet{Name: "Other"}, SetCalculationMode{Manual: true},
		SetCells{Sheet: "Sheet1", Cells: [][]Cell{{{Formula: "2+3"}}}},
		SetCells{Sheet: "Other", Cells: [][]Cell{{{Formula: "5+6"}}}},
	)
	if err := w.RecalcSheet(t.Context(), "Sheet1"); err != nil {
		t.Fatal(err)
	}
	if w.Sheet("Sheet1").Cell(0, 0).Value.Num != 5 || w.Sheet("Other").Cell(0, 0).Value.Kind != Empty {
		t.Fatal("calculation did not stay within the selected worksheet")
	}
	copy := reopenAdvancedWorkbook(t, w)
	if !copy.ManualCalculation() {
		t.Fatal("manual calculation setting did not survive save and reopen")
	}
}

func TestCalculationDiagnosticsAndModeRoundTrip(t *testing.T) {
	book := NewWorkbook()
	defer book.Close()
	mustDo(t, book, SetCells{Sheet: "Sheet1", Cells: [][]Cell{{{Formula: "B1+1"}, {Formula: "A1+1"}}}},
		SetCalculationMode{Mode: "autoNoTable"})
	count, refs, err := book.CalculationDiagnostics(t.Context())
	if err != nil || count != 2 || len(refs) != 2 || book.ActiveSheet().Cell(0, 0).Value.Kind != Empty {
		t.Fatalf("diagnosis returned %d formulas, %v cycles, error %v", count, refs, err)
	}
	copy := reopenAdvancedWorkbook(t, book)
	if got := copy.CalculationMode(); got != "autoNoTable" {
		t.Fatalf("calculation mode = %q", got)
	}
	if !book.Undo() || book.CalculationMode() != "auto" {
		t.Fatal("undo did not restore automatic mode")
	}
}
