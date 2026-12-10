package shell

import (
	"math"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/ui/docview"
)

func TestWordTextDirectionRibbon(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	d := driverFor(s)
	e := s.activeDocument().editor
	e.Paste(strings.Repeat("竖排正文 abc。", 60))
	d.Settle()
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.page"))
	choose := func(key string) {
		t.Helper()
		click(t, d, a11y.RoleButton, i18n.T("doc.parity.textDirection"))
		click(t, d, a11y.RoleMenuItem, i18n.T(key))
	}
	choose("doc.parity.directionVertical")
	p := e.Layout.Pages[0]
	if p.TextDirection != "tbRl" || p.BodyRotation() != 1 {
		t.Fatalf("first page direction = %q", p.TextDirection)
	}
	want := docview.Pos{Path: []int{0}, Offset: 5}
	idx, caret, _, ok := e.VisualCaret(want)
	if idx != 0 || !ok {
		t.Fatal("caret unavailable in vertical text")
	}
	x, y := p.BodyDisplayPoint(caret.X, caret.Y+caret.H/2)
	u, v := p.BodyLogicalPoint(x, y)
	if math.Abs(u-caret.X) > .01 || math.Abs(v-(caret.Y+caret.H/2)) > .01 {
		t.Fatal("physical to logical point round trip failed")
	}
	if got, ok := e.HitTest(0, u, v); !ok || docview.Compare(got, want) != 0 {
		t.Fatalf("vertical hit test = %v", got)
	}
	frames := wordPrintFrames(s.activeDocument(), []int{1}, false)
	if _, err := renderWordPrintPage(frames[0], 1, false); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "vertical.docx")
	if err := e.Document.Save(t.Context(), file); err != nil {
		t.Fatal(err)
	}
	disk, err := docx.Open(t.Context(), file)
	if err != nil || disk.Sections[0].TextDirection != "tbRl" {
		t.Fatalf("vertical direction did not round trip: %v", err)
	}
	choose("doc.parity.directionHorizontal")
	if e.Layout.Pages[0].BodyRotation() != 0 {
		t.Fatal("horizontal direction not restored")
	}
}
