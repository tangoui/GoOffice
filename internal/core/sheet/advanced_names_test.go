package sheet

import "testing"

func TestEditDefinedNameRoundTrip(t *testing.T) {
	w := NewWorkbook()
	defer w.Close()
	name := w.ActiveSheet().Name()
	old := DefinedName{Name: "Sales_Value", Ref: "Sheet1!$A$1", Scope: "Workbook"}
	local := DefinedName{Name: "Sales_Value", Ref: "Sheet1!$B$1", Scope: name}
	if err := w.Do(EditDefinedName{After: &old}, EditDefinedName{After: &local}); err != nil {
		t.Fatal(err)
	}
	next := DefinedName{Name: "Revenue", Ref: "Sheet1!$A$2:$A$4", Scope: "Workbook"}
	if err := w.Do(EditDefinedName{Before: &old, After: &next}); err != nil {
		t.Fatal(err)
	}
	duplicate := DefinedName{Name: "sales_value", Ref: "Sheet1!$B$3", Scope: name}
	if err := w.Do(EditDefinedName{Before: &next, After: &duplicate}); err == nil {
		t.Fatal("duplicate name in the same scope replaced the existing name")
	}
	if !w.Undo() || !w.Redo() {
		t.Fatal("name edit undo/redo")
	}
	reopened := reopenAdvancedWorkbook(t, w)
	if got := reopened.DefinedNames(); len(got) != 2 || got[0] != local || got[1] != next {
		t.Fatalf("defined names: %+v", got)
	}
	if err := reopened.Do(EditDefinedName{Before: &next}); err != nil {
		t.Fatal(err)
	}
	if got := reopenAdvancedWorkbook(t, reopened).DefinedNames(); len(got) != 1 || got[0] != local {
		t.Fatalf("delete removed the wrong defined name: %+v", got)
	}
}

func TestDefinedNameRenameUpdatesFormulasWithoutChangingText(t *testing.T) {
	w := NewWorkbook()
	defer w.Close()
	ws := w.ActiveSheet().Name()
	old := DefinedName{Name: "Sales_Value", Ref: "Sheet1!$A$1", Scope: "Workbook"}
	cell := Cell{Formula: `IF(Sales_Value>0,"Sales_Value",Sales_Value+1)`}
	if err := w.Do(EditDefinedName{After: &old}, SetCells{Sheet: ws, At: Ref{Col: 1}, Cells: [][]Cell{{cell}}}); err != nil {
		t.Fatal(err)
	}
	newName := old
	newName.Name = "Revenue"
	if err := w.Do(EditDefinedName{Before: &old, After: &newName}); err != nil {
		t.Fatal(err)
	}
	if got := reopenAdvancedWorkbook(t, w).ActiveSheet().Cell(0, 1).Formula; got != `IF(Revenue>0,"Sales_Value",Revenue+1)` {
		t.Fatalf("renamed references: %s", got)
	}
}
