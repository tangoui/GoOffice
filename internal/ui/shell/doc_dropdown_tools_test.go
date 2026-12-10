package shell

import (
	"path/filepath"
	"testing"

	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/sheet"
)

func TestWordEfficiencyExtractTables(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	d := driverFor(s)
	v := s.activeDocument()
	v.editor.Document.ReplaceBlocks(0, 0, []docx.Block{
		docx.TableFromText("Name\tValue\nCam\t=1+1", "\t"),
		docx.TableFromText("Notes\nSecond table", "\t"),
	})
	d.Settle()
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.tools"))
	click(t, d, a11y.RoleButton, i18n.T("doc.dropdown.efficiencyTools"))
	click(t, d, a11y.RoleMenuItem, i18n.T("doc.dropdown.extractTables"))
	x := s.activeXLS()
	if x == nil || len(x.book.Sheets()) != 2 {
		t.Fatal("table extraction did not create a two-sheet workbook")
	}
	path := filepath.Join(t.TempDir(), "tables.xlsx")
	if err := x.book.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	disk, err := sheet.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer disk.Close()
	if first, second := disk.Sheets()[0].Cell(1, 1), disk.Sheets()[1].Cell(1, 0); first.Value.Str != "=1+1" || first.Formula != "" || second.Value.Str != "Second table" {
		t.Fatalf("extracted cells did not round trip: %+v, %+v", first, second)
	}
}
