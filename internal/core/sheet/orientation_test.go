package sheet

import "testing"

func TestTextOrientationRoundTrip(t *testing.T) {
	w := NewWorkbook()
	defer w.Close()
	name := w.ActiveSheet().Name()
	rotation := 135
	mustDo(t, w, SetCells{Sheet: name, Cells: [][]Cell{{literal("Tilted")}}},
		SetStyle{Sheet: name, Rng: rectangle(0, 0, 0, 0), Patch: StylePatch{TextRotation: &rotation}})
	copy := reopenAdvancedWorkbook(t, w)
	cell := copy.ActiveSheet().Cell(0, 0)
	if got := copy.Style(cell.StyleID).TextRotation; got != rotation {
		t.Fatalf("rotation = %d, want %d", got, rotation)
	}
}
