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

func TestWordTableOfFiguresRibbon(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	d := driverFor(s)
	v := s.activeDocument()
	e := v.editor
	e.Paste("Figures")
	e.Enter(false)
	figure := i18n.T("word.caption.figure")
	e.InsertCaption(figure, "Quarterly sales")
	e.Enter(false)
	e.InsertCaption(i18n.T("word.caption.table"), "Revenue detail")
	e.SetCaret(docview.Pos{Path: []int{0}}, false)
	d.Settle()
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.references"))
	click(t, d, a11y.RoleButton, i18n.T("doc.parity.figureTable"))
	click(t, d, a11y.RoleMenuItem, figure)
	checkTable := func(pages []layout.Page, pageLabel string) {
		t.Helper()
		for _, page := range pages {
			for _, box := range page.Body {
				if p, ok := box.(layout.ParaBox); ok && p.TOC {
					var text strings.Builder
					for _, run := range p.Runs {
						text.WriteString(run.Text)
					}
					if !strings.Contains(text.String(), "Quarterly sales\t"+pageLabel) || strings.Contains(text.String(), "Revenue detail") {
						t.Fatalf("incorrect figure contents: %q", text.String())
					}
					return
				}
			}
		}
		t.Fatal("no rendered table of figures")
	}
	checkTable(v.pages(), "1")
	for idx, block := range e.Document.Body {
		if p, ok := block.(*docx.Paragraph); ok && !strings.Contains(p.Text(), "\t") && strings.Contains(p.Text(), "Quarterly sales") {
			e.SetCaret(docview.Pos{Path: []int{idx}}, false)
			e.FormatParagraphs(func(props *docx.ParaProps) { props.PageBreakBefore = true })
			break
		}
	}
	d.Settle()
	click(t, d, a11y.RoleButton, i18n.T("word.insert.updateTable"))
	checkTable(v.pages(), "2")
	path := filepath.Join(t.TempDir(), "figures.docx")
	if err := e.Document.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	disk, err := docx.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	p, ok := disk.Body[1].(*docx.Paragraph)
	if !ok || len(p.Inlines) != 1 {
		t.Fatal("figure table paragraph did not round trip")
	}
	field, ok := p.Inlines[0].(*docx.Field)
	if !ok || !strings.Contains(field.Instruction, "TOC \\c") || !strings.Contains(p.Text(), "Quarterly sales\t2") {
		t.Fatalf("saved figure table = %+v", p.Inlines[0])
	}
	checkTable(layout.LayoutDoc(disk, docShaper{}, layout.Options{}).Pages, "2")
}
