package sheet

import "testing"

func TestDataValidationRoundTripAndReplace(t *testing.T) {
	w := NewWorkbook()
	defer w.Close()
	name := w.ActiveSheet().Name()
	rule := ValidationRule{Type: "list", Choices: []string{"已付", "A & B", "未付"}, AllowBlank: true}
	if err := w.Do(SetValidation{Sheet: name, Range: rectangle(0, 0, 2, 0), Rule: &rule}); err != nil {
		t.Fatal(err)
	}
	reopened := reopenAdvancedWorkbook(t, w)
	atA1, atA2 := Ref{}, Ref{Row: 1}
	valid := Value{Kind: String, Str: "A & B"}
	invalid := Value{Kind: String, Str: "错误"}
	if err := reopened.ValidateInput(name, atA1, Cell{Value: valid}); err != nil {
		t.Fatal(err)
	}
	if reopened.ValidateInput(name, atA1, Cell{Value: invalid}) == nil {
		t.Fatal("out-of-list value accepted")
	}
	numeric := ValidationRule{Type: "whole", Operator: "between", First: "2", Second: "8"}
	if err := reopened.Do(SetValidation{Sheet: name, Range: rectangle(1, 0, 1, 0), Rule: &numeric}); err != nil {
		t.Fatal(err)
	}
	replaced := reopenAdvancedWorkbook(t, reopened)
	if replaced.ValidateInput(name, atA1, Cell{Value: valid}) != nil || replaced.ValidateInput(name, atA2, Cell{Value: valid}) == nil {
		t.Fatal("replacing A2 changed A1 or failed to enforce new rule")
	}
	num := Cell{Value: Value{Kind: Number, Num: 4}}
	if err := replaced.ValidateInput(name, atA2, num); err != nil {
		t.Fatal(err)
	}
	if err := reopened.Do(SetValidation{Sheet: name, Range: rectangle(1, 0, 1, 0)}); err != nil || !reopened.Undo() || !reopened.Redo() {
		t.Fatalf("clear validation undo/redo: %v", err)
	}
	if reopened.ValidateInput(name, atA2, Cell{Value: invalid}) != nil {
		t.Fatal("cleared rule still rejects input")
	}
}
