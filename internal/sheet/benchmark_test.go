package sheet

import (
	"path/filepath"
	"testing"
)

func BenchmarkOpenBig(b *testing.B) {
	b.ReportAllocs()
	ctx := b.Context()
	for b.Loop() {
		w, err := Open(ctx, filepath.Join("testdata", "big.xlsx"))
		if err != nil {
			b.Fatal(err)
		}
		last := w.ActiveSheet().Cell(99999, 19)
		if err := w.Close(); err != nil {
			b.Fatal(err)
		}
		if last != numeric(0) {
			b.Fatalf("last cell = %+v", last)
		}
	}
}

func BenchmarkIterViewport(b *testing.B) {
	w, err := Open(b.Context(), filepath.Join("testdata", "big.xlsx"))
	if err != nil {
		b.Fatal(err)
	}
	defer w.Close()
	s := w.ActiveSheet()
	viewport := rectangle(49999, 0, 50048, 19)
	b.ReportAllocs()
	for b.Loop() {
		visited := 0
		s.Iter(viewport, func(_, _ int, _ Cell) bool {
			visited++
			return true
		})
		if visited != 1000 {
			b.Fatalf("visited %d cells, want 1000", visited)
		}
	}
}

func BenchmarkRecalcFanout10k(b *testing.B) {
	w := NewWorkbook()
	defer w.Close()
	cells := make([][]Cell, 10000)
	for r := range cells {
		cells[r] = []Cell{{Formula: "A$1*2"}}
	}
	mustDo(b, w,
		SetCells{Sheet: "Sheet1", Cells: [][]Cell{{numeric(1)}}},
		SetCells{Sheet: "Sheet1", At: Ref{Col: 1}, Cells: cells},
	)
	ctx := b.Context()
	if err := w.Recalc(ctx, nil); err != nil {
		b.Fatal(err)
	}
	dirty := []Ref{{Sheet: "Sheet1"}}
	b.ReportAllocs()
	value := 1.0
	for b.Loop() {
		value++
		mustDo(b, w, SetCells{Sheet: "Sheet1", Cells: [][]Cell{{numeric(value)}}})
		if err := w.Recalc(ctx, dirty); err != nil {
			b.Fatal(err)
		}
		if w.calc.evaluated != 10000 || w.ActiveSheet().Cell(9999, 1) != (Cell{
			Formula: "A$1*2", Value: Value{Kind: Number, Num: 2 * value},
		}) {
			b.Fatal("did not recalculate 10,000 formulas")
		}
	}
}

func BenchmarkSetCellsPaste1000(b *testing.B) {
	w := NewWorkbook()
	defer w.Close()
	s := w.ActiveSheet()
	patches := [2]SetCells{{Sheet: s.Name()}, {Sheet: s.Name()}}
	for i := range patches {
		cells := make([][]Cell, 50)
		for r := range cells {
			cells[r] = make([]Cell, 20)
			for c := range cells[r] {
				cells[r][c] = numeric(float64(i*1000 + r*20 + c))
			}
		}
		patches[i].Cells = cells
	}
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		mustDo(b, w, patches[i])
		// Measure a paste without retaining every prior 1,000-cell inverse.
		w.history.undo = nil
		i = 1 - i
	}
}
