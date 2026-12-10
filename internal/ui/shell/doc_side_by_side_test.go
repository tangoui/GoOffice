package shell

import (
	"math"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/docx"
)

func TestWordSideBySideRibbon(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	path := filepath.Join(t.TempDir(), "Reference.docx")
	text := strings.Repeat("Paragraph for A and B. ", 2500)
	ref := docx.New()
	ref.InsertParagraph(0, &docx.Paragraph{Inlines: []docx.Inline{&docx.Run{Text: text}}})
	if err := ref.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	s.opener = func(k kind.Kind) ([]string, error) {
		if k != kind.DOC {
			t.Errorf("comparison opened a %v picker", k)
		}
		return []string{path}, nil
	}
	d := ui.NewDriver(s.Draw, ui.DriverOptions{Width: 1760, Height: 850, Accessibility: true})
	d.Settle()
	left := s.activeDocument()
	left.editor.Paste(text)
	d.Settle()
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.view"))
	click(t, d, a11y.RoleButton, i18n.T("doc.parity.sideBySide"))
	pair := left.sideBySide
	if pair == nil || pair.title != "Reference.docx" || !pair.right.comparisonPreview {
		t.Fatal("comparison did not load the second document")
	}
	d.Scroll(geom.Pt(250, 520), 420)
	d.Settle()
	if left.scrollY <= 0 || math.Abs(float64(pair.right.scrollY-left.scrollY)) > 2 {
		t.Fatalf("scroll mismatch after left gesture: %v / %v", left.scrollY, pair.right.scrollY)
	}
	d.Scroll(geom.Pt(1200, 520), 280)
	d.Settle()
	if left.scrollY <= 420 || math.Abs(float64(pair.right.scrollY-left.scrollY)) > 2 {
		t.Fatalf("scroll mismatch after right gesture: %v / %v", left.scrollY, pair.right.scrollY)
	}
	click(t, d, a11y.RoleButton, i18n.T("doc.parity.syncScrolling"))
	before := left.scrollY
	d.Scroll(geom.Pt(1200, 520), 210)
	d.Settle()
	if left.scrollY != before || pair.right.scrollY <= before {
		t.Fatalf("independent scroll = %v / %v", left.scrollY, pair.right.scrollY)
	}
	click(t, d, a11y.RoleButton, i18n.T("doc.parity.resetCompare"))
	if left.scrollY != 0 || pair.right.scrollY != 0 {
		t.Fatalf("reset scroll = %v / %v", left.scrollY, pair.right.scrollY)
	}
	click(t, d, a11y.RoleButton, i18n.T("doc.parity.sideBySide"))
	if left.sideBySide != nil {
		t.Fatal("comparison did not close")
	}
}
