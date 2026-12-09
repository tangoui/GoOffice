package sheet

import (
	"context"
	"path/filepath"
	"testing"
)

func reopenAdvancedWorkbook(t *testing.T, w *Workbook) *Workbook {
	t.Helper()
	path := filepath.Join(t.TempDir(), "advanced.xlsx")
	if err := w.Save(context.Background(), path); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reopened.Close() })
	return reopened
}

func TestAdvancedConditionalFormatsRoundTrip(t *testing.T) {
	w := NewWorkbook()
	defer w.Close()
	name := w.ActiveSheet().Name()
	var rows [][]Cell
	for _, value := range []float64{0, 40, 100} {
		cell := Cell{Value: Value{Kind: Number, Num: value}}
		rows = append(rows, []Cell{cell, cell, cell, cell, cell, cell, cell})
	}
	if err := w.Do(SetCells{Sheet: name, Cells: rows}); err != nil {
		t.Fatal(err)
	}
	green := "C6EFCE"
	red := "FFC7CE"
	for i, rule := range []CondRule{
		{Kind: CondIconSet, IconSet: IconArrows},
		{Kind: CondIconSet, IconSet: IconTrafficLights},
		{Kind: CondIconSet, IconSet: IconStars},
		{Kind: CondBottom, N: 2, Style: StylePatch{Fill: &red}},
		{Kind: CondAboveAverage, Style: StylePatch{Fill: &green}},
		{Kind: CondBelowAverage, Style: StylePatch{Fill: &red}},
		{Kind: CondIconSet, IconSet: IconArrows, ReverseIcons: true, IconsOnly: true},
	} {
		if err := w.Do(AddCondFmt{Sheet: name, Rng: Range{Start: Ref{Col: i}, End: Ref{Row: 2, Col: i}}, Rule: rule}); err != nil {
			t.Fatalf("rule %d: %v", i, err)
		}
	}
	if !w.Undo() || w.ActiveSheet().ConditionalIconAt(0, 6).Set != "" || !w.Redo() {
		t.Fatal("conditional format undo/redo")
	}
	s := reopenAdvancedWorkbook(t, w).ActiveSheet()
	for col, set := range []IconSet{IconArrows, IconTrafficLights, IconStars} {
		for row := range rows {
			got := s.ConditionalIconAt(row, col)
			if got.Set != set || got.Level != row || got.Only {
				t.Errorf("icon at (%d,%d): %+v", row, col, got)
			}
		}
	}
	if got := s.ConditionalIconAt(0, 6); got.Level != 2 || !got.Only {
		t.Errorf("reversed icons only: %+v", got)
	}
	for col, matches := range [][]bool{{true, true, false}, {false, false, true}, {true, true, false}} {
		for row, match := range matches {
			patch, _, ok := s.CondStyle(row, col+3)
			if ok != match || match && patch.Fill == nil {
				t.Errorf("style at (%d,%d): %+v %v", row, col+3, patch, ok)
			}
		}
	}
}

func TestStarsAreVisibleWithoutCoreConditionalRules(t *testing.T) {
	w := NewWorkbook()
	defer w.Close()
	name := w.ActiveSheet().Name()
	cell := Cell{Value: Value{Kind: Number, Num: 42}}
	if err := w.Do(SetCells{Sheet: name, Cells: [][]Cell{{cell}}},
		AddCondFmt{Sheet: name, Rule: CondRule{Kind: CondIconSet, IconSet: IconStars}}); err != nil {
		t.Fatal(err)
	}
	if got := reopenAdvancedWorkbook(t, w).ActiveSheet().ConditionalIconAt(0, 0); got.Set != IconStars {
		t.Fatalf("missing extension-only icon: %+v", got)
	}
}

func TestConditionalIconAndAverageShareTheSameRange(t *testing.T) {
	w := NewWorkbook()
	defer w.Close()
	name := w.ActiveSheet().Name()
	region := rectangle(0, 0, 1, 0)
	values := [][]Cell{{{Value: Value{Kind: Number, Num: 10}}}, {{Value: Value{Kind: Number, Num: 60}}}}
	if err := w.Do(SetCells{Sheet: name, Cells: values}); err != nil {
		t.Fatal(err)
	}
	fill := "FFC7CE"
	for _, rule := range []CondRule{
		{Kind: CondIconSet, IconSet: IconArrows},
		{Kind: CondBelowAverage, Style: StylePatch{Fill: &fill}},
	} {
		if err := w.Do(AddCondFmt{Sheet: name, Rng: region, Rule: rule}); err != nil {
			t.Fatal(err)
		}
	}
	s := reopenAdvancedWorkbook(t, w).ActiveSheet()
	if icon := s.ConditionalIconAt(0, 0); icon.Set != IconArrows {
		t.Errorf("icon set on shared range: %+v", icon)
	}
	if p, _, ok := s.CondStyle(0, 0); !ok || p.Fill == nil || *p.Fill != fill {
		t.Errorf("average style on shared range: %+v", p)
	}
}
