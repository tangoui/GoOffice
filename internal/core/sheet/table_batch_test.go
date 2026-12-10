package sheet

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestWorksheetBatchRoundTrip(t *testing.T) {
	w := NewWorkbook()
	defer w.Close()
	cell := func(text string) Cell { return Cell{Value: Value{Kind: String, Str: text}} }
	mustDo(t, w, SetCells{Sheet: "Sheet1", Cells: [][]Cell{
		{cell("Region"), cell("Revenue")},
		{cell("North"), {Value: Value{Kind: Number, Num: 5}}},
		{cell("South"), {Value: Value{Kind: Number, Num: 8}}},
		{cell("North"), {Value: Value{Kind: Number, Num: 12}}},
	}})
	mustDo(t, w, SplitWorksheetData{Sheet: "Sheet1", Region: rectangle(0, 0, 3, 1), KeyColumn: 0, Header: true})
	mustDo(t, w, MergeWorksheetData{Name: "Combined", Sources: []WorksheetDataRange{
		{Sheet: "North", Region: rectangle(1, 0, 2, 1)},
		{Sheet: "South", Region: rectangle(1, 0, 1, 1)},
	}})
	copy := reopenAdvancedWorkbook(t, w)
	if north := copy.Sheet("North"); north == nil || north.Cell(2, 1).Value.Num != 12 {
		t.Fatal("split sheet is missing a group row")
	}
	if merged := copy.Sheet("Combined"); merged == nil || merged.Cell(2, 1).Value.Num != 8 {
		t.Fatal("merged sheet is missing the appended range")
	}
	out := t.TempDir()
	if err := w.ExportWorksheets(t.Context(), out, []string{"North", "South"}); err != nil {
		t.Fatal(err)
	}
	single, err := Open(t.Context(), filepath.Join(out, "North.xlsx"))
	if err != nil {
		t.Fatal(err)
	}
	defer single.Close()
	if len(single.Sheets()) != 1 || single.ActiveSheet().Name() != "North" || single.ActiveSheet().Cell(2, 1).Value.Num != 12 {
		t.Fatal("exported file is missing selected worksheet data")
	}
	if err := w.ExportWorksheets(t.Context(), out, []string{"Combined", "North"}); !errors.Is(err, os.ErrExist) {
		t.Fatalf("duplicate export returned %v", err)
	}
	if _, err := os.Stat(filepath.Join(out, "Combined.xlsx")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("failed export published a partial result")
	}
}
