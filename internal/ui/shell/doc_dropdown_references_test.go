package shell

import (
	"path/filepath"
	"testing"

	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/docx"
)

func TestWordReferencesDropdowns(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	d := driverFor(s)
	v := s.activeDocument()
	v.editor.Paste("Chapter")
	v.editor.ApplyStyle("Heading1")
	v.editor.InsertFigureTable("Figure")
	d.Settle()
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.references"))
	for _, key := range []string{"doc.dropdown.insertTOC", "doc.dropdown.removeTOC"} {
		click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.tableOfContents"))
		click(t, d, a11y.RoleMenuItem, i18n.T(key))
	}
	if v.editor.Layout.Pages[0].Body == nil || !v.editor.Undo() || !v.editor.Redo() {
		t.Fatal("directory change did not reach the editor history")
	}
	click(t, d, a11y.RoleButton, i18n.T("shell.commands.settings"))
	click(t, d, a11y.RoleMenuItem, i18n.T("doc.dropdown.noteSettings"))
	if _, ok := d.A11yFind(a11y.RoleDialog, i18n.T("doc.dropdown.noteSettings")); !ok {
		t.Fatal("footnote numbering dialog missing")
	}
	v.insert.noteSettings.start = "7"
	d.Settle()
	click(t, d, a11y.RoleButton, i18n.T("sheet.advanced.ok"))
	file := filepath.Join(t.TempDir(), "refs.docx")
	if err := v.editor.Document.Save(t.Context(), file); err != nil {
		t.Fatal(err)
	}
	opened, err := docx.Open(t.Context(), file)
	if err != nil {
		t.Fatal(err)
	}
	if opened.NoteNumbering(false).Start != 7 {
		t.Fatalf("on-disk footnote numbering = %+v", opened.NoteNumbering(false))
	}
	heading, figure := 0, 0
	for _, block := range opened.Body {
		if p, ok := block.(*docx.Paragraph); ok {
			for _, item := range p.Inlines {
				if field, ok := item.(*docx.Field); ok {
					if field.Instruction == "TOC \\c \"Figure\"" {
						figure++
					} else {
						heading++
					}
				}
			}
		}
	}
	if heading != 0 || figure != 1 {
		t.Fatalf("reopened document has %d heading and %d figure tables", heading, figure)
	}
}
