package sheet

import "testing"

func TestDuplicateEntryRuleRoundTrip(t *testing.T) {
	w := NewWorkbook()
	defer w.Close()
	rng := rectangle(0, 0, 3, 0)
	mustDo(t, w, SetCells{Sheet: "Sheet1", Cells: [][]Cell{{literal("A*")}, {literal("a*")}, {literal("AB")}}},
		SetDuplicateEntryRule{Sheet: "Sheet1", Range: rng})
	reopened := reopenAdvancedWorkbook(t, w)
	at := Ref{Row: 3}
	if err := reopened.ValidateInput("Sheet1", at, literal("A*")); err == nil {
		t.Fatal("duplicate was allowed")
	}
	if err := reopened.ValidateInput("Sheet1", at, literal("AC")); err != nil {
		t.Fatal(err)
	}
	counts := reopened.ActiveSheet().DuplicateCounts(rng)
	if len(counts) != 1 || counts[0].Count != 2 || counts[0].Value.Str != "A*" {
		t.Fatalf("counts = %+v", counts)
	}
	mustDo(t, reopened, SetDuplicateEntryRule{Sheet: "Sheet1", Range: rng, Clear: true})
	if err := reopened.ValidateInput("Sheet1", at, literal("A*")); err != nil {
		t.Fatal(err)
	}
}

func TestClearDuplicateHighlightsPreservesOtherRules(t *testing.T) {
	w := NewWorkbook()
	defer w.Close()
	rng := rectangle(0, 0, 3, 0)
	fill := "FFC7CE"
	mustDo(t, w, AddCondFmt{Sheet: "Sheet1", Rng: rng, Rule: CondRule{Kind: CondGreater, First: Value{Kind: Number, Num: 2}, Style: StylePatch{Fill: &fill}}},
		AddCondFmt{Sheet: "Sheet1", Rng: rng, Rule: CondRule{Kind: CondDuplicate, Style: StylePatch{Fill: &fill}}},
		ClearDuplicateHighlights{Sheet: "Sheet1", Range: rng})
	reopened := reopenAdvancedWorkbook(t, w)
	rules := reopened.ActiveSheet().conditions
	if len(rules) != 1 || rules[0].rule.Kind != CondGreater {
		t.Fatalf("rules = %+v", rules)
	}
}
