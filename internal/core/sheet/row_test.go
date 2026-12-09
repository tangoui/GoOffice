package sheet

import (
	"slices"
	"testing"
)

func TestCellRowPromotionAndClone(t *testing.T) {
	row := newCellRow(narrowRowLimit)
	want := Cell{Value: Value{Kind: Number, Num: 42}, StyleID: 2}
	for col := narrowRowLimit; col > 0; col-- {
		row.put(col*2, want)
	}
	clone := row.clone()
	row.put(6, Cell{Formula: "A1"})
	row.put(0, want)
	if row.wide == nil || !slices.Equal(row.columns(nil, 0, 6), []int{0, 2, 4, 6}) {
		t.Fatalf("promoted row columns: %v", row.columns(nil, 0, 16))
	}
	row.remove(4)
	if row.get(4) != (Cell{}) || clone.get(4) != want || clone.get(6) != want {
		t.Fatal("row edit changed the saved copy")
	}
}
