package sheet

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestPrintTitlesCaptionsAndStructureRoundTrip(t *testing.T) {
	book := NewWorkbook()
	defer book.Close()
	rows, cols := PrintTracks{1, 2}, PrintTracks{1, 3}
	if err := book.Do(
		SetPrintTitles{Sheet: "Sheet1", Rows: rows, Columns: cols},
		SetPrintHeaderFooter{Sheet: "Sheet1", Header: "&CReport", Footer: "&CFinance"},
		ProtectWorkbook{Enable: true, Password: "test workbook password"},
	); err != nil {
		t.Fatal(err)
	}
	if err := book.Do(AddSheet{Name: "Second"}); !errors.Is(err, ErrWorkbookStructureLocked) {
		t.Fatalf("added a worksheet while locked: %v", err)
	}
	if err := book.Do(SetCells{Sheet: "Sheet1", Cells: [][]Cell{{{Value: Value{Kind: String, Str: "cell editable"}}}}}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "settings.xlsx")
	if err := book.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	v := reopened.ActiveSheet().PrintSettings()
	if v.TitleRows != rows || v.TitleColumns != cols || v.Header != "&CReport" || v.Footer != "&CFinance" || !reopened.StructureLocked() {
		t.Fatalf("reopened settings %+v, locked %v", v, reopened.StructureLocked())
	}
	if err := reopened.Do(ProtectWorkbook{Password: "wrong"}); err == nil || !reopened.StructureLocked() {
		t.Fatal("wrong password unlocked the workbook")
	}
	if err := reopened.Do(ProtectWorkbook{Password: "test workbook password"}); err != nil || reopened.StructureLocked() {
		t.Fatalf("unlock failed: %v", err)
	}
	if !reopened.Undo() || !reopened.StructureLocked() {
		t.Fatal("undo did not restore workbook protection")
	}
}
