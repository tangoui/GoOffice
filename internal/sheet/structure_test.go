package sheet

import (
	"bytes"
	"path/filepath"
	"slices"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestInsertRowShiftsRefs(t *testing.T) {
	w := NewWorkbook()
	defer w.Close()
	mustDo(t, w, AddSheet{Name: "表 2"},
		SetCells{Sheet: "Sheet1", Cells: [][]Cell{{numeric(8), {Formula: "A3"}, {Formula: "$A$1"}}}},
		SetCells{Sheet: "表 2", Cells: [][]Cell{{{Formula: "Sheet1!$A$3+A3"}}}},
		InsertRows{Sheet: "Sheet1", At: 1, N: 1},
	)
	s := w.Sheet("Sheet1")
	if s.Cell(0, 1).Formula != "A4" || s.Cell(0, 2).Formula != "$A$1" {
		t.Errorf("insert shifted formulas to %q and %q", s.Cell(0, 1).Formula, s.Cell(0, 2).Formula)
	}
	if got := w.Sheet("表 2").Cell(0, 0).Formula; got != "Sheet1!$A$4+A3" {
		t.Errorf("cross-sheet formula shifted to %q", got)
	}
}

func TestDeleteRowAdjustsRefs(t *testing.T) {
	w := NewWorkbook()
	defer w.Close()
	mustDo(t, w,
		SetCells{Sheet: "Sheet1", Cells: [][]Cell{{{Formula: "A3"}, {Formula: "SUM(D1:D5)"}}, {}, {numeric(9)}, {numeric(4)}}},
		DeleteRows{Sheet: "Sheet1", At: 2, N: 1},
	)
	s := w.Sheet("Sheet1")
	if s.Cell(0, 0).Formula != "#REF!" || s.Cell(0, 1).Formula != "SUM(D1:D4)" || s.Cell(2, 0) != numeric(4) {
		t.Fatalf("formula and cells after delete: %+v, %+v, %+v", s.Cell(0, 0), s.Cell(0, 1), s.Cell(2, 0))
	}
	if !w.Undo() || w.Undo() || !w.Redo() || s.Cell(0, 0).Formula != "#REF!" {
		t.Fatal("structural batch with formula edit did not undo and redo")
	}
}

func TestDeleteColAdjustsRefs(t *testing.T) {
	w := NewWorkbook()
	defer w.Close()
	mustDo(t, w, AddSheet{Name: "Other"},
		SetCells{Sheet: "Sheet1", Cells: [][]Cell{{numeric(2), numeric(4), numeric(6)}}},
		SetCells{Sheet: "Other", Cells: [][]Cell{{{Formula: "Sheet1!$B1"}, {Formula: "SUM(Sheet1!A1:C1)"}}}},
		DeleteCols{Sheet: "Sheet1", At: 1, N: 1},
	)
	s := w.Sheet("Other")
	if s.Cell(0, 0).Formula != "#REF!" || s.Cell(0, 1).Formula != "SUM(Sheet1!A1:B1)" || w.Sheet("Sheet1").Cell(0, 1) != numeric(6) {
		t.Fatalf("after delete: %+v and %+v", s.Cell(0, 0), s.Cell(0, 1))
	}
}

func TestMergeShift(t *testing.T) {
	w := NewWorkbook()
	defer w.Close()
	const name = "Sheet1"
	mustDo(t, w, Merge{Sheet: name, Rng: rectangle(1, 0, 1, 1)})
	if err := w.file.SetConditionalFormat(name, "C3:C5", []excelize.ConditionalFormatOptions{
		{Type: "cell", Criteria: ">", Value: "3"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := w.file.AutoFilter(name, "D4:E6", nil); err != nil {
		t.Fatal(err)
	}
	mustDo(t, w, InsertRows{Sheet: name, At: 1, N: 1}, InsertCols{Sheet: name, At: 0, N: 1})
	if got := w.Sheet(name).Merges(); !slices.Equal(got, []Range{rectangle(2, 1, 2, 2)}) {
		t.Errorf("shifted merge = %+v", got)
	}
	cf, err := w.file.GetConditionalFormats(name)
	if err != nil || len(cf["D4:D6"]) != 1 {
		t.Errorf("shifted conditional format = %+v, %v", cf, err)
	}
	path := filepath.Join(t.TempDir(), "shift.xlsx")
	if err := w.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	const part = "xl/worksheets/sheet1.xml"
	if data := zipParts(t, path, part)[part]; !bytes.Contains(data, []byte(`<autoFilter ref="E5:F7"`)) {
		t.Errorf("shifted sheet has no filter on E5:F7")
	}
}

func TestRenameAndDeleteUpdateExplicitRefs(t *testing.T) {
	w := NewWorkbook()
	defer w.Close()
	mustDo(t, w, AddSheet{Name: "Old"},
		SetCells{Sheet: "Sheet1", Cells: [][]Cell{{{Formula: "Old!A1"}}}},
		RenameSheet{From: "Old", To: "新 表"},
	)
	s := w.Sheet("Sheet1")
	if got := s.Cell(0, 0).Formula; got != "'新 表'!A1" {
		t.Errorf("after rename = %q", got)
	}
	mustDo(t, w, DeleteSheet{Name: "新 表"})
	if got := s.Cell(0, 0).Formula; got != "#REF!" {
		t.Errorf("after delete = %q", got)
	}
}
