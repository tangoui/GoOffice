package shell

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/ui/docview"
	"onepage-office/internal/ui/layout"
)

func TestWordLineNumbersMenu(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	d := driverFor(s)
	v := s.activeDocument()
	for i, value := range []string{"First", "Second", "Third", "Fourth"} {
		if i != 0 {
			v.editor.Enter(false)
		}
		v.editor.Paste(value)
	}
	v.editor.SetCaret(docview.Pos{Path: []int{2}}, false)
	v.editor.FormatParagraphs(func(p *docx.ParaProps) { p.PageBreakBefore = true })
	d.Settle()
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.page"))
	selectMode := func(key string) {
		click(t, d, a11y.RoleButton, i18n.T("doc.parity.lineNumbers"))
		click(t, d, a11y.RoleMenuItem, i18n.T(key))
	}
	checkPage := func(page int, want []int) {
		t.Helper()
		var labels []int
		for _, item := range v.pages()[page].LineNumbers {
			labels = append(labels, item.Number)
		}
		if !slices.Equal(labels, want) {
			t.Fatalf("page %d numbers = %v, want %v", page+1, labels, want)
		}
	}
	selectMode("doc.parity.linesContinuous")
	checkPage(0, []int{1, 2})
	checkPage(1, []int{3, 4})
	selectMode("doc.parity.linesPerPage")
	checkPage(1, []int{1, 2})
	selectMode("doc.parity.linesSuppress")
	checkPage(1, []int{1})
	file := filepath.Join(t.TempDir(), "numbers.docx")
	if err := v.editor.Document.Save(t.Context(), file); err != nil {
		t.Fatal(err)
	}
	reopened, err := docx.Open(t.Context(), file)
	if err != nil {
		t.Fatal(err)
	}
	got := layout.LayoutDoc(reopened, docShaper{}, layout.Options{}).Pages[1].LineNumbers
	if len(got) != 1 || got[0].Number != 1 {
		t.Fatalf("reopened second page numbers = %v", got)
	}
	selectMode("ribbon.toolbar.none")
	checkPage(0, nil)
	checkPage(1, nil)
}
