package sheet

import (
	"slices"
	"testing"
)

// A repeated viewport query must observe edge changes and spill replacement.
func TestBoundsAfterCachedRead(t *testing.T) {
	s := newSheet("Sheet1")
	s.setCell(2, 5, Cell{StyleID: 1})
	s.setCell(7, 1, Cell{Value: Value{Kind: Number, Num: 1}})
	check := func(rows, cols int) {
		t.Helper()
		if r, c := s.Bounds(); r != rows || c != cols {
			t.Fatalf("bounds = %dx%d, want %dx%d", r, c, rows, cols)
		}
	}
	check(8, 6)
	s.setCell(2, 5, Cell{})
	check(8, 2)
	s.setSpill(15, 9, Value{Kind: Number, Num: 2})
	check(16, 10)
	s.clearSpill()
	check(8, 2)
}

func TestSparseIter(t *testing.T) {
	s := newSheet("Sheet1")
	s.setCell(0, 0, Cell{Value: Value{Kind: Number, Num: 42}})
	s.setCell(4, 6, Cell{Formula: "A1*2"})
	s.setCell(1048575, 16383, Cell{Value: Value{Kind: Bool}})
	s.setCell(99, 8, Cell{StyleID: 1})

	var got [][2]int
	s.Iter(Range{End: Ref{Row: 1048575, Col: 16383}}, func(r, c int, cell Cell) bool {
		got = append(got, [2]int{r, c})
		return true
	})
	want := [][2]int{{0, 0}, {4, 6}, {1048575, 16383}}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	got = nil
	s.Iter(Range{Start: Ref{Row: 4}, End: Ref{Row: 5, Col: 6}}, func(r, c int, cell Cell) bool {
		got = append(got, [2]int{r, c})
		return false
	})
	if !slices.Equal(got, want[1:2]) {
		t.Fatalf("viewport got %v, want %v", got, want[1:2])
	}
	s.setCell(1048575, 16383, Cell{})
	if rows, cols := s.Bounds(); rows != 100 || cols != 9 {
		t.Fatalf("shrunk bounds = %d × %d, want 100 × 9", rows, cols)
	}
	if s.ColWidth(1) != 8.43 || s.RowHeight(1) != 15 {
		t.Fatal("incorrect default dimensions")
	}
}
