package sheet

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestUndoRedoEach(t *testing.T) {
	bold := true
	rng := Range{Start: Ref{Row: 1}, End: Ref{Row: 1, Col: 1}}
	for _, tc := range []struct {
		name string
		op   Op
		got  func(*Workbook) bool
	}{
		{"cells", SetCells{Sheet: "Sheet1", At: Ref{Row: 1}, Cells: [][]Cell{{{Value: Value{Kind: Number, Num: 9}}}}}, func(w *Workbook) bool {
			return w.Sheet("Sheet1").Cell(1, 0).Value.Num == 9
		}},
		{"style", SetStyle{Sheet: "Sheet1", Rng: rng, Patch: StylePatch{Bold: &bold}}, func(w *Workbook) bool {
			return w.Style(w.Sheet("Sheet1").Cell(1, 0).StyleID).Font.Bold
		}},
		{"insert rows", InsertRows{Sheet: "Sheet1", At: 0, N: 1}, func(w *Workbook) bool {
			return w.Sheet("Sheet1").Cell(1, 0).Value.Num == 7
		}},
		{"delete rows", DeleteRows{Sheet: "Sheet1", At: 0, N: 1}, func(w *Workbook) bool {
			s := w.Sheet("Sheet1")
			return s.Cell(0, 0).Formula != "" && s.Cell(0, 2).Value.Kind == Empty
		}},
		{"insert cols", InsertCols{Sheet: "Sheet1", At: 0, N: 1}, func(w *Workbook) bool {
			return w.Sheet("Sheet1").Cell(0, 1).Value.Num == 7
		}},
		{"delete cols", DeleteCols{Sheet: "Sheet1", At: 0, N: 1}, func(w *Workbook) bool {
			return w.Sheet("Sheet1").Cell(0, 0).Value.Str == "007"
		}},
		{"merge", Merge{Sheet: "Sheet1", Rng: rng}, func(w *Workbook) bool {
			return slices.Contains(w.Sheet("Sheet1").Merges(), rng)
		}},
		{"unmerge", Unmerge{Sheet: "Sheet1", Rng: Range{Start: Ref{Row: 2}, End: Ref{Row: 2, Col: 1}}}, func(w *Workbook) bool {
			return len(w.Sheet("Sheet1").Merges()) == 0
		}},
		{"column width", SetColWidth{Sheet: "Sheet1", Col: 0, Width: 31}, func(w *Workbook) bool {
			return w.Sheet("Sheet1").ColWidth(0) == 31
		}},
		{"row height", SetRowHeight{Sheet: "Sheet1", Row: 0, Height: 35}, func(w *Workbook) bool {
			return w.Sheet("Sheet1").RowHeight(0) == 35
		}},
		{"hidden", SetHidden{Sheet: "Sheet1", IsRow: true, Index: 0, Hidden: true}, func(w *Workbook) bool {
			return w.Sheet("Sheet1").Hidden(true, 0)
		}},
		{"freeze", SetFreeze{Sheet: "Sheet1", Rows: 2, Cols: 1}, func(w *Workbook) bool {
			r, c := w.Sheet("Sheet1").Freeze()
			return r == 2 && c == 1
		}},
		{"add sheet", AddSheet{Name: "New"}, func(w *Workbook) bool {
			return w.Sheet("New") != nil
		}},
		{"delete sheet", DeleteSheet{Name: "表 2"}, func(w *Workbook) bool {
			return w.Sheet("表 2") == nil
		}},
		{"rename sheet", RenameSheet{From: "表 2", To: "Renamed"}, func(w *Workbook) bool {
			return w.Sheet("Renamed") != nil && w.Sheet("表 2") == nil
		}},
		{"move sheet", MoveSheet{Name: "Sheet1", Index: 1}, func(w *Workbook) bool {
			return w.Sheets()[1].Name() == "Sheet1"
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := openFixture(t, "basic.xlsx")
			if tc.got(w) {
				t.Fatal("result already present before edit")
			}
			if err := w.Do(tc.op); err != nil {
				t.Fatal(err)
			}
			if !tc.got(w) {
				t.Fatal("edit did not apply")
			}
			if !w.Undo() || tc.got(w) {
				t.Fatal("undo did not restore original state")
			}
			if !w.Redo() || !tc.got(w) {
				t.Fatal("redo did not restore edited state")
			}
		})
	}
}

func TestBatchUndo(t *testing.T) {
	w := NewWorkbook()
	defer w.Close()
	var changes []Change
	w.OnChange(func(c Change) { changes = append(changes, c) })
	s := w.Sheets()[0]
	a, b := Cell{Value: Value{Kind: String, Str: "a"}}, Cell{Value: Value{Kind: String, Str: "b"}}
	if err := w.Do(
		SetCells{Sheet: s.Name(), Cells: [][]Cell{{a}}},
		SetCells{Sheet: s.Name(), At: Ref{Col: 1}, Cells: [][]Cell{{b}}},
		SetHidden{Sheet: s.Name(), IsRow: true, Index: 0, Hidden: true},
	); err != nil {
		t.Fatal(err)
	}
	if s.Cell(0, 0) != a || s.Cell(0, 1) != b || !s.Hidden(true, 0) || len(changes) != 3 {
		t.Fatalf("batch result has cells %+v and %+v, hidden %v, changes %+v",
			s.Cell(0, 0), s.Cell(0, 1), s.Hidden(true, 0), changes)
	}
	if !w.Undo() || w.Undo() || s.Cell(0, 0) != (Cell{}) || s.Cell(0, 1) != (Cell{}) || s.Hidden(true, 0) {
		t.Fatal("batch required more than one undo")
	}
	if !w.Redo() || s.Cell(0, 0) != a || s.Cell(0, 1) != b || !s.Hidden(true, 0) {
		t.Fatal("redo did not restore batch")
	}
}

func TestBatchFailureRestoresCells(t *testing.T) {
	w := openFixture(t, "basic.xlsx")
	s := w.Sheet("Sheet1")
	before := s.Cell(0, 0)
	changes := 0
	w.OnChange(func(Change) { changes++ })
	if err := w.Do(
		SetCells{Sheet: s.Name(), Cells: [][]Cell{{{Value: Value{Kind: Number, Num: 32}}}}},
		SetCells{Sheet: s.Name(), At: Ref{Col: MaxCols - 1}, Cells: [][]Cell{{{}, {}}}},
	); err == nil {
		t.Fatal("out-of-bounds batch succeeded")
	}
	if s.Cell(0, 0) != before || w.Dirty() || w.Undo() || changes != 0 {
		t.Fatal("failed edit changed the worksheet or its history")
	}
}

func TestDirty(t *testing.T) {
	w := NewWorkbook()
	defer w.Close()
	edit := func(value float64) {
		t.Helper()
		if err := w.Do(SetCells{Sheet: "Sheet1", Cells: [][]Cell{{{Value: Value{Kind: Number, Num: value}}}}}); err != nil {
			t.Fatal(err)
		}
	}
	edit(1)
	if err := w.Save(t.Context(), filepath.Join(t.TempDir(), "book.xlsx")); err != nil {
		t.Fatal(err)
	}
	if w.Dirty() {
		t.Fatal("book remains dirty after save")
	}
	edit(2)
	if !w.Dirty() || !w.Undo() || w.Dirty() {
		t.Fatal("dirty status does not follow the saved revision")
	}
	if !w.Undo() {
		t.Fatal("could not undo past save")
	}
	edit(3)
	if !w.Dirty() || w.Redo() {
		t.Fatal("divergent history reused the saved revision or redo stack")
	}
}
