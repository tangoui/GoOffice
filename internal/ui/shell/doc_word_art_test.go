package shell

import (
	"path/filepath"
	"testing"

	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/docx"
)

func TestWordArtRibbon(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	d := driverFor(s)
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.insert"))
	click(t, d, a11y.RoleButton, i18n.T("doc.parity.wordArt"))
	click(t, d, a11y.RoleTextbox, i18n.T("ribbon.toolbar.text"))
	d.Type("Title")
	d.Settle()
	click(t, d, a11y.RoleCheckbox, i18n.T("doc.parity.wordArtShadow"))
	click(t, d, a11y.RoleButton, i18n.T("sheet.advanced.ok"))
	e := s.activeDocument().editor
	if art := e.CurrentWordArt(); art == nil || art.Text != "Title" || !art.Shadow {
		t.Fatalf("inserted word art = %+v", art)
	}
	click(t, d, a11y.RoleButton, i18n.T("doc.parity.wordArt"))
	s.activeDocument().wordArt.value = "Revised title"
	d.Settle()
	click(t, d, a11y.RoleButton, i18n.T("sheet.advanced.ok"))
	if art := e.CurrentWordArt(); art == nil || art.Text != "Revised title" {
		t.Fatalf("updated word art = %+v", art)
	}
	if !e.Undo() || e.CurrentWordArt().Text != "Title" || !e.Redo() {
		t.Fatal("word art edits did not participate in history")
	}
	file := filepath.Join(t.TempDir(), "wordart.docx")
	if err := e.Document.Save(t.Context(), file); err != nil {
		t.Fatal(err)
	}
	disk, err := docx.Open(t.Context(), file)
	if err != nil {
		t.Fatal(err)
	}
	art, ok := disk.Body[0].(*docx.Paragraph).Inlines[0].(*docx.WordArt)
	if !ok || art.Text != "Revised title" || !art.Shadow || art.Color != "2B6CF0" {
		t.Fatalf("saved word art = %+v", art)
	}
}
