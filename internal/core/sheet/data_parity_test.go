package sheet

import "testing"

func TestReapplyFilterRefreshesStoredVisibility(t *testing.T) {
	w := NewWorkbook()
	defer w.Close()
	name := w.ActiveSheet().Name()
	mustDo(t, w, SetCells{Sheet: name, Cells: [][]Cell{{literal("Kind")}, {literal("A")}, {literal("B")}}},
		SetFilter{Sheet: name, Rng: rectangle(0, 0, 2, 0), Col: 0, Allowed: []string{"A"}},
		SetCells{Sheet: name, At: Ref{Row: 2}, Cells: [][]Cell{{literal("A")}}},
		ReapplyFilter{Sheet: name})
	shown, err := w.file.GetRowVisible(name, 3)
	if err != nil || !shown || !w.ActiveSheet().FilteredColumn(0) {
		t.Fatalf("row visible = %v, filter retained = %v, err = %v", shown, w.ActiveSheet().FilteredColumn(0), err)
	}
}

func TestInvalidCellsUsesExistingValues(t *testing.T) {
	w := NewWorkbook()
	defer w.Close()
	name := w.ActiveSheet().Name()
	mustDo(t, w, SetCells{Sheet: name, Cells: [][]Cell{{literal("yes")}, {literal("no")}}},
		SetValidation{Sheet: name, Range: rectangle(0, 0, 99, 0), Rule: &ValidationRule{Type: "list", Choices: []string{"yes"}, AllowBlank: true}})
	invalid, err := w.InvalidCells(name)
	if err != nil || len(invalid) != 1 || invalid[0] != (Ref{Row: 1}) {
		t.Fatalf("invalid = %v, err = %v", invalid, err)
	}
}

func TestCompareDataAcrossSheets(t *testing.T) {
	w := NewWorkbook()
	defer w.Close()
	name := w.ActiveSheet().Name()
	mustDo(t, w, AddSheet{Name: "Reference"},
		SetCells{Sheet: name, Cells: [][]Cell{{literal("Alpha"), numeric(7)}, {literal("Beta"), numeric(8)}}},
		SetCells{Sheet: "Reference", Cells: [][]Cell{{literal("alpha")}}})
	op := CompareData{Sheet: name, Source: rectangle(0, 0, 1, 1),
		Reference: rectangle(0, 0, 0, 0), ReferenceSheet: "Reference", ResultSheet: "Unique"}
	mustDo(t, w, op)
	result := w.Sheet("Unique")
	if result == nil || result.Cell(0, 0) != literal("Beta") || result.Cell(0, 1) != numeric(8) {
		t.Fatalf("unique values were not extracted")
	}
	if !w.Undo() || w.Sheet("Unique") != nil {
		t.Fatal("undo did not remove the result sheet")
	}
	op.ResultSheet, op.Duplicates = "", true
	mustDo(t, w, op)
	cell := w.Sheet(name).Cell(0, 0)
	if cell.Value.Str != "Alpha" || w.Style(cell.StyleID).Fill == "" || w.Sheet(name).Cell(1, 0).StyleID != 0 {
		t.Fatal("only duplicate values should be marked")
	}
}

func TestConsolidateMatchesRowAndColumnLabels(t *testing.T) {
	w := NewWorkbook()
	defer w.Close()
	name := w.ActiveSheet().Name()
	mustDo(t, w, AddSheet{Name: "Feb"},
		SetCells{Sheet: name, Cells: [][]Cell{{{}, literal("Sales")}, {literal("North"), numeric(3)}, {literal("West"), numeric(11)}}},
		SetCells{Sheet: "Feb", Cells: [][]Cell{{{}, literal("Sales")}, {literal("West"), numeric(2)}, {literal("North"), numeric(7)}}},
		ConsolidateData{Sheet: name, At: Ref{Col: 3}, Function: "average", TopLabels: true, LeftLabels: true,
			Sources: []DataSource{{name, rectangle(0, 0, 2, 1)}, {"Feb", rectangle(0, 0, 2, 1)}}})
	ws := w.Sheet(name)
	if ws.Cell(0, 4).Value.Str != "Sales" || ws.Cell(1, 3).Value.Str != "North" ||
		ws.Cell(1, 4).Value.Num != 5 || ws.Cell(2, 4).Value.Num != 6.5 {
		t.Fatal("consolidation did not match labels and average values")
	}
}
