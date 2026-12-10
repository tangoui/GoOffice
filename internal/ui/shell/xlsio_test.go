package shell

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/sheet"
)

func xlsFixture() string {
	return filepath.Join("..", "..", "core", "sheet", "testdata", "m2", "四季度销售汇总.xlsx")
}

func TestOpenSaveXlsx(t *testing.T) {
	s := newTestShell(t, kind.Home)
	path := filepath.Join(t.TempDir(), "sheet.xlsx")
	data, err := os.ReadFile(xlsFixture())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	s.OpenPaths([]string{path})
	x := s.activeXLS()
	if x == nil || x.book == nil {
		t.Fatal("opening XLSX did not attach its workbook")
	}
	for _, i := range []int{4, 5, 8, 9} {
		item := s.fileMenuItems()[i]
		if item.Stage != "" || item.Run == nil {
			t.Errorf("file menu item %q is unavailable", item.Label)
		}
	}
	t.Cleanup(func() { s.releaseXLS(x.doc) })
	if err := x.setCellInput(x.book.ActiveSheet().Name(), sheet.Ref{Row: 16}, "保存验证"); err != nil {
		t.Fatal(err)
	}
	if err := s.reg.Run("undo"); err != nil || x.book.ActiveSheet().Cell(16, 0).Value.Str != "" {
		t.Fatalf("document undo did not restore the cell: %v", err)
	}
	if err := s.reg.Run("redo"); err != nil || x.book.ActiveSheet().Cell(16, 0).Value.Str != "保存验证" {
		t.Fatalf("document redo did not restore the edit: %v", err)
	}
	if err := s.reg.Run("print"); err != nil || !x.printView.open || len(x.printView.pages) == 0 {
		t.Fatalf("document print did not open the sheet preview: %v", err)
	}
	x.printView.open = false
	if err := s.reg.Run("save"); err != nil || x.doc.Dirty {
		t.Fatal("save did not clear the dirty flag")
	}
	reopened, err := sheet.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if v := reopened.ActiveSheet().Cell(16, 0).Value.Str; v != "保存验证" {
		t.Fatalf("reopened text = %q", v)
	}
	if err := os.WriteFile(path, []byte("由其他程序写入"), 0600); err != nil {
		t.Fatal(err)
	}
	if s.saveXLS(x, false, false) || !x.save.conflict {
		t.Fatal("external change did not request confirmation")
	}
}

func TestCSVSaveAsWarnsSingleSheet(t *testing.T) {
	s := newTestShell(t, kind.Home)
	s.OpenPaths([]string{xlsFixture()})
	x := s.activeXLS()
	t.Cleanup(func() { s.releaseXLS(x.doc) })
	path := filepath.Join(t.TempDir(), "out.csv")
	s.xlsOutput = func(string) (string, error) { return path, nil }
	if err := s.reg.Run("saveas"); err != nil || !x.save.csv || x.save.path != path {
		t.Fatal("CSV save did not ask about the active worksheet")
	}
	if err := s.writeXLS(x, path); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), "2026 年四季度销售汇总") || strings.Contains(string(data), "2026 年十月销售明细") {
		t.Fatalf("CSV output did not contain exactly the active worksheet, %v", err)
	}
}

func TestPrintPagination(t *testing.T) {
	book, err := sheet.Open(t.Context(), xlsFixture())
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	ws := book.ActiveSheet()
	rng := xlsRange(0, 0, 179, 21)
	pages := paginateXLS(ws, rng, 794, 1123, xlsFitWidth, true)
	if len(pages) < 2 || len(pages[0].columns) != 22 {
		t.Fatalf("fit width pagination produced %d pages", len(pages))
	}
	rows := 0
	for _, p := range pages {
		rows += len(p.rows)
		if len(p.columns) != 22 {
			t.Fatal("column group was split")
		}
	}
	if rows != 180 {
		t.Fatalf("printed %d rows, want 180", rows)
	}
	data, err := makeXLSPrintPDF(pages[:2], true, true, false)
	if err != nil || !strings.HasPrefix(string(data), "%PDF-") {
		t.Fatalf("print output was not a PDF: %v", err)
	}
}
