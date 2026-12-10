package shell

import (
	"path/filepath"
	"testing"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/docx"
)

func TestWordInsertDropdowns(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	d := ui.NewDriver(s.Draw, ui.DriverOptions{Width: 1760, Height: 850, Accessibility: true})
	defer d.Runner().Close()
	d.Settle()
	v := s.activeDocument()
	e := v.editor
	e.Paste("A\tB\nC\tD")
	e.SelectAll()
	d.Settle()
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.insert"))
	chooseTable := func(key string) {
		t.Helper()
		click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.table"))
		click(t, d, a11y.RoleMenuItem, i18n.T(key))
		click(t, d, a11y.RoleButton, i18n.T("sheet.advanced.ok"))
	}
	chooseTable("doc.dropdown.textToTable")
	table, _, _ := e.TableAtCaret()
	if table == nil || len(table.Rows) != 2 || table.Rows[1].Cells[1].Blocks[0].(*docx.Paragraph).Text() != "D" {
		t.Fatalf("converted table = %+v", table)
	}
	chooseTable("doc.dropdown.tableToText")
	if got := e.Document.BodyText(); got != "A\tB\nC\tD\n" {
		t.Fatalf("converted text = %q", got)
	}
	if err := e.SetHeaderFooter(0, "default", true, "Footer text", true); err != nil {
		t.Fatal(err)
	}
	d.Settle()
	click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.pageNumber"))
	click(t, d, a11y.RoleMenuItem, i18n.T("doc.dropdown.removePageNumber"))
	click(t, d, a11y.RoleButton, i18n.T("doc.parity.blankPage"))
	click(t, d, a11y.RoleMenuItem, i18n.T("word.view.landscape"))
	if secs := e.Document.Sections; len(secs) != 3 || !secs[1].Landscape || secs[2].Landscape {
		t.Fatalf("landscape blank page sections = %+v", secs)
	}
	path := filepath.Join(t.TempDir(), "insert.docx")
	if err := e.Document.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	disk, err := docx.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	footer := disk.Footers[disk.Sections[0].FooterRefs["default"]][0].(*docx.Paragraph)
	if footer.Text() != "Footer text" || len(footer.Inlines) != 1 || !disk.Sections[1].Landscape {
		t.Fatalf("footer or blank page did not round trip: %q", footer.Text())
	}
}

func TestWordInsertBarcode(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	d := ui.NewDriver(s.Draw, ui.DriverOptions{Width: 1960, Height: 850, Accessibility: true})
	defer d.Runner().Close()
	d.Settle()
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.insert"))
	for _, key := range []string{"doc.dropdown.barcode", "doc.dropdown.qrCode"} {
		click(t, d, a11y.RoleButton, i18n.T("doc.dropdown.moreObjects"))
		click(t, d, a11y.RoleMenuItem, i18n.T(key))
		click(t, d, a11y.RoleTextbox, i18n.T("doc.dropdown.barcodeContent"))
		d.Type("ABC-2026")
		d.Settle()
		click(t, d, a11y.RoleButton, i18n.T("sheet.advanced.ok"))
	}
	file := filepath.Join(t.TempDir(), "codes.docx")
	if err := s.activeDocument().editor.Document.Save(t.Context(), file); err != nil {
		t.Fatal(err)
	}
	opened, err := docx.Open(t.Context(), file)
	if err != nil {
		t.Fatal(err)
	}
	var codes int
	for _, inline := range opened.Body[0].(*docx.Paragraph).Inlines {
		if im, ok := inline.(*docx.Image); ok && len(opened.ImageData(im)) > 0 {
			codes++
		}
	}
	if codes != 2 {
		t.Fatalf("saved barcode and QR images = %d", codes)
	}
}
