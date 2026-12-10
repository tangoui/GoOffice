package shell

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/ui/docview"
	"onepage-office/internal/ui/layout"
)

func TestWordIndexRibbon(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	d := driverFor(s)
	e := s.activeDocument().editor
	e.Paste("Terms")
	e.Enter(false)
	e.Paste("Grapes")
	e.SelectParagraph(docview.Pos{Path: []int{1}})
	d.Settle()
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.references"))
	click(t, d, a11y.RoleButton, i18n.T("doc.parity.markIndex"))
	click(t, d, a11y.RoleButton, i18n.T("sheet.advanced.ok"))
	if text := e.Document.Body[1].(*docx.Paragraph).Text(); text != "Grapes" {
		t.Fatalf("marking index replaced selection: %q", text)
	}
	e.SetCaret(docview.Pos{Path: []int{0}}, false)
	d.Settle()
	click(t, d, a11y.RoleButton, i18n.T("doc.parity.insertIndex"))
	if got := e.Layout.IndexText(); got != "Grapes\t1" {
		t.Fatalf("initial index = %q", got)
	}
	e.SetCaret(docview.Pos{Path: []int{2}, Offset: 6}, false)
	e.Enter(false)
	e.FormatParagraphs(func(props *docx.ParaProps) { props.PageBreakBefore = true })
	e.Paste("Other fruit")
	e.MarkIndexEntry("Grapes")
	e.MarkIndexEntry("Apples")
	d.Settle()
	click(t, d, a11y.RoleButton, i18n.T("doc.parity.updateIndex"))
	want := "Apples\t2\nGrapes\t1, 2"
	if got := e.Layout.IndexText(); got != want {
		t.Fatalf("updated index = %q, want %q", got, want)
	}
	name := filepath.Join(t.TempDir(), "index.docx")
	if err := e.Document.Save(t.Context(), name); err != nil {
		t.Fatal(err)
	}
	disk, err := docx.Open(t.Context(), name)
	if err != nil {
		t.Fatal(err)
	}
	if p := disk.Body[1].(*docx.Paragraph); !strings.Contains(p.Text(), want) {
		t.Fatalf("saved index cache = %q", p.Text())
	}
	if got := layout.LayoutDoc(disk, docShaper{}, layout.Options{}).IndexText(); got != want {
		t.Fatalf("reopened index = %q", got)
	}
}
