package shell

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/ui/layout"
)

func TestWordDropCapRibbon(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	d := driverFor(s)
	e := s.activeDocument().editor
	body := "É" + strings.Repeat("criture et mise en page. ", 20)
	e.Paste(body)
	d.Settle()
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.insert"))
	choose := func(key string) {
		t.Helper()
		click(t, d, a11y.RoleButton, i18n.T("doc.parity.dropCap"))
		click(t, d, a11y.RoleMenuItem, i18n.T(key))
	}
	choose("doc.parity.dropCapInText")
	blocks := e.Document.Body
	if len(blocks) != 2 || blocks[0].(*docx.Paragraph).Text() != "É" {
		t.Fatalf("invalid drop cap blocks: %v", blocks)
	}
	page := e.Layout.Pages[0]
	cap, rest := page.Body[0].(layout.ParaBox), page.Body[1].(layout.ParaBox)
	if !cap.DropCap || cap.Y != rest.Y || rest.Lines[0].X <= cap.Width {
		t.Fatalf("first line does not wrap beside initial: cap=%+v first=%+v", cap.Bounds(), rest.Lines[0])
	}
	file := filepath.Join(t.TempDir(), "initial.docx")
	if err := e.Document.Save(t.Context(), file); err != nil {
		t.Fatal(err)
	}
	disk, err := docx.Open(t.Context(), file)
	if err != nil {
		t.Fatal(err)
	}
	p := disk.Body[0].(*docx.Paragraph)
	if p.Props.DropCap != "drop" || p.Props.DropCapLines != 3 || p.Text() != "É" {
		t.Fatalf("saved paragraph frame = %+v", p.Props)
	}
	choose("doc.parity.dropCapMargin")
	page = e.Layout.Pages[0]
	cap, rest = page.Body[0].(layout.ParaBox), page.Body[1].(layout.ParaBox)
	if cap.X+cap.Width >= rest.X || rest.Lines[0].X != 0 {
		t.Fatal("margin initial overlaps the body")
	}
	choose("ribbon.toolbar.none")
	if len(e.Document.Body) != 1 || e.Document.BodyText() != body {
		t.Fatalf("removing initial changed body: %q", e.Document.BodyText())
	}
}
