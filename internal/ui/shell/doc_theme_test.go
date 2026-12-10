package shell

import (
	"path/filepath"
	"testing"

	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/ui/layout"
)

func TestWordThemeRibbon(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	d := driverFor(s)
	e := s.activeDocument().editor
	e.InsertInline(&docx.Run{Text: "Themed", Props: docx.RunProps{
		FontASCIITheme: "majorHAnsi", ColorTheme: "accent1",
	}})
	d.Settle()
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.page"))
	click(t, d, a11y.RoleButton, i18n.T("doc.parity.themes"))
	click(t, d, a11y.RoleMenuItem, i18n.T("doc.parity.themeClassic"))
	assertStyle := func(doc *docx.Document) {
		t.Helper()
		paragraph := doc.Body[0].(*docx.Paragraph)
		run := paragraph.Inlines[0].(*docx.Run)
		props := layout.EffectiveRunProps(doc, paragraph, run.Props)
		if theme := doc.SmartArtTheme(); theme == nil || theme.Name != "Classic" || props.FontASCII != "Georgia" || props.Color != "9A3412" {
			t.Fatalf("theme or effective formatting: %+v / %+v", theme, props)
		}
	}
	assertStyle(e.Document)
	if !e.Undo() || e.Document.ThemePart() != "" || !e.Redo() {
		t.Fatal("theme could not be undone and reapplied")
	}
	name := filepath.Join(t.TempDir(), "theme.docx")
	if err := e.Document.Save(t.Context(), name); err != nil {
		t.Fatal(err)
	}
	disk, err := docx.Open(t.Context(), name)
	if err != nil {
		t.Fatal(err)
	}
	assertStyle(disk)
}
