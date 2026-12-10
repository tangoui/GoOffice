package shell

import (
	"path/filepath"
	"testing"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/input"

	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/docx"
)

func TestDocumentCanvasOpensAndEditsDOCX(t *testing.T) {
	file := filepath.Join(t.TempDir(), "编辑.docx")
	model := docx.New()
	model.InsertParagraph(0, &docx.Paragraph{Inlines: []docx.Inline{&docx.Run{Text: "会员"}}})
	if err := model.Save(t.Context(), file); err != nil {
		t.Fatal(err)
	}
	s := newTestShell(t, kind.Home)
	s.OpenPaths([]string{file})
	driver := driverFor(s)
	if _, ok := driver.A11yFind(a11y.RoleTextbox, "文字编辑区"); !ok {
		t.Fatal("DOCX editor not on screen")
	}
	click(t, driver, a11y.RoleTextbox, "文字编辑区")
	driver.Key(input.KeyEnd, 0)
	driver.Type("系统")
	driver.Settle()
	view := s.activeDocument()
	if view == nil || view.editor.Document.Body[0].(*docx.Paragraph).Text() != "会员系统" || !s.ws.Active().Dirty {
		t.Fatal("editing did not reach the Word model")
	}
}
