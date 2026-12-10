package sheet

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"onepage-office/internal/core/ooxml/opc"
)

func openFixture(t *testing.T, name string) *Workbook {
	t.Helper()
	w, err := Open(t.Context(), filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Close() })
	return w
}

func TestOpenBasic(t *testing.T) {
	w := openFixture(t, "basic.xlsx")
	s := w.Sheet("Sheet1")
	if len(w.Sheets()) != 2 || w.Sheet("表 2") == nil || s == nil {
		t.Fatalf("unexpected sheets: %v", w.Sheets())
	}
	for col, want := range []Value{
		{Kind: Number, Num: 7}, {Kind: String, Str: "007"}, {Kind: Bool, Bool: true},
	} {
		if got := s.Cell(0, col).Value; got != want {
			t.Errorf("column %d = %+v, want %+v", col, got, want)
		}
	}
	if cell := s.Cell(1, 0); cell.Formula != "A1*2" || cell.Value != (Value{Kind: Number, Num: 14}) {
		t.Errorf("formula cell: %+v", cell)
	}
	if style := w.Style(s.Cell(0, 0).StyleID); !style.Font.Bold || style.Fill != "FFF2CC" {
		t.Errorf("style = %+v", style)
	}
	if rows, cols := s.Freeze(); rows != 1 || cols != 0 || !s.Hidden(false, 5) {
		t.Errorf("freeze %d/%d, hidden F=%v", rows, cols, s.Hidden(false, 5))
	}
	if !slices.Equal(s.Merges(), []Range{{Start: Ref{Row: 2}, End: Ref{Row: 2, Col: 1}}}) {
		t.Errorf("merges = %+v", s.Merges())
	}
	if s.RowHeight(0) != 22 || s.ColWidth(0) != 24 {
		t.Errorf("dimensions = %v/%v", s.RowHeight(0), s.ColWidth(0))
	}
}

func TestSaveRoundTrip(t *testing.T) {
	w := openFixture(t, "basic.xlsx")
	s := w.Sheet("Sheet1")
	original := s.Cell(0, 1)
	want := s.Cell(0, 0)
	want.Value.Num = 11
	if err := w.writeCell(s, 0, 0, want); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "copy.xlsx")
	if err := w.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	s = reopened.Sheet("Sheet1")
	if s.Cell(0, 0) != want || s.Cell(0, 1) != original {
		t.Fatalf("reopened cells: %+v, %+v", s.Cell(0, 0), s.Cell(0, 1))
	}
}

func zipParts(t *testing.T, path string, names ...string) map[string][]byte {
	t.Helper()
	z, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	out := make(map[string][]byte)
	for _, name := range names {
		f, err := z.Open(name)
		if err != nil {
			t.Fatal(err)
		}
		out[name], err = io.ReadAll(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
	return out
}

func TestPreserveUnknownParts(t *testing.T) {
	w := openFixture(t, "unknown.xlsx")
	s := w.Sheet("Sheet1")
	if err := w.writeCell(s, 0, 0, Cell{Value: Value{Kind: Number, Num: 12}}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "copy.xlsx")
	if err := w.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	names := []string{"xl/charts/chart1.xml", "customXml/item1.xml", "xl/vbaProject.bin", "xl/pivotTables/pivotTable1.xml", "_rels/.rels"}
	before := zipParts(t, "testdata/unknown.xlsx", names...)
	for name, after := range zipParts(t, path, append(names, "[Content_Types].xml")...) {
		if name == "[Content_Types].xml" {
			for _, part := range names[:4] {
				if !bytes.Contains(after, []byte("/"+part)) {
					t.Errorf("missing content type for %s", part)
				}
			}
		} else if !bytes.Equal(before[name], after) {
			t.Errorf("%s changed", name)
		}
	}
}

func TestCSVDetect(t *testing.T) {
	for _, name := range []string{"gbk.csv", "bom.csv", "semicolon.csv"} {
		t.Run(name, func(t *testing.T) {
			w, err := OpenCSV(t.Context(), filepath.Join("testdata", name))
			if err != nil {
				t.Fatal(err)
			}
			defer w.Close()
			s := w.Sheets()[0]
			if r, c := s.Bounds(); r != 3 || c != 3 {
				t.Fatalf("bounds = %d/%d", r, c)
			}
			for row, values := range [][]string{{"名称", "序号", "备注"}, {"苹果", "1", "上\n下"}, {"橘子", "2", "完"}} {
				for col, want := range values {
					if got := valueText(s.Cell(row, col).Value); got != want {
						t.Errorf("(%d,%d) got %q, want %q", row, col, got, want)
					}
				}
			}
		})
	}
}

func TestSaveAtomic(t *testing.T) {
	w := openFixture(t, "basic.xlsx")
	dir := t.TempDir()
	path := filepath.Join(dir, "original.xlsx")
	original := []byte("original")
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0700)
	if err := w.Save(t.Context(), path); err == nil {
		t.Fatal("save succeeded in a read-only directory")
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, original) {
		t.Fatalf("original changed: %q, %v", got, err)
	}
	if got, err := os.ReadDir(dir); err != nil || len(got) != 1 {
		t.Fatalf("directory contains %v, %v", got, err)
	}
}

func TestSaveCancelsBeforeReplacing(t *testing.T) {
	w := openFixture(t, "basic.xlsx")
	path := filepath.Join(t.TempDir(), "copy.csv")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := w.Save(ctx, path); err != context.Canceled {
		t.Fatalf("save error = %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("destination exists or stat failed: %v", err)
	}
}

func TestCSVExportsActiveValuesOnly(t *testing.T) {
	w := openFixture(t, "basic.xlsx")
	if err := w.SetActiveSheet("表 2"); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "current.csv")
	if err := w.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "数据\n" {
		t.Fatalf("CSV = %q, %v", data, err)
	}
}

func TestSaveAtomicCleansUpAfterRenameFailure(t *testing.T) {
	w := openFixture(t, "basic.xlsx")
	dir := t.TempDir()
	path := filepath.Join(dir, "occupied.xlsx")
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(path, "keep")
	if err := os.WriteFile(marker, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := w.Save(t.Context(), path); err == nil {
		t.Fatal("saved a workbook over a nonempty directory")
	}
	if data, err := os.ReadFile(marker); err != nil || string(data) != "original" {
		t.Fatalf("original changed: %q, %v", data, err)
	}
	if got, err := os.ReadDir(dir); err != nil || len(got) != 1 {
		t.Fatalf("directory contains %v, %v", got, err)
	}
}

func TestBlankSharedStringKeepsStyleAndFormula(t *testing.T) {
	fixture := "xl/worksheets/sheet1.xml"
	xml, err := os.ReadFile("testdata/blank-shared-string.xml")
	if err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "blank.xlsx")
	original, err := os.ReadFile("testdata/basic.xlsx")
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := opc.Open(bytes.NewReader(original), int64(len(original)))
	if err != nil {
		t.Fatal(err)
	}
	pkg.Part(fixture).SetData(xml)
	var out bytes.Buffer
	if err := pkg.Save(&out); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, out.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	book, err := Open(t.Context(), dst)
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	s := book.Sheet("Sheet1")
	if got := s.Cell(0, 0); got != (Cell{StyleID: 1}) {
		t.Fatalf("styled blank = %+v", got)
	}
	if got := s.Cell(0, 1).Value; got != (Value{Kind: String, Str: "007"}) {
		t.Fatalf("shared string ID zero = %+v", got)
	}
	if got := s.Cell(0, 2); got != (Cell{StyleID: 1, Formula: `IF(TRUE,"","x")`}) {
		t.Fatalf("formula without cached value = %+v", got)
	}
}
