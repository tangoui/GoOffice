package shell

import (
	"slices"
	"testing"

	"github.com/tangoui/tango/ui"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/ui/docview"
)

func wordSemanticViews() []ribbonSemanticCase {
	find := semanticCase("home", "查找替换", "查找…")
	find.fill = func(t *testing.T, d *ui.Driver) {
		semanticType(t, d, i18n.T("word.review.findWhat"), "Second paragraph")
	}
	find.confirm = i18n.T("word.review.findNext")
	find.cancel = i18n.T("shell.commands.close")
	find.checkUI = func(t *testing.T, s *Shell, _ *ui.Driver) {
		v := s.activeDocument()
		semanticEqual(t, "search match count", len(v.review.matches), 1)
		semanticEqual(t, "search selection", v.editor.SelectedText(), "Second paragraph")
	}
	goTo := semanticCase("home", "查找替换", "定位…")
	goTo.setup = func(_ *testing.T, s *Shell) {
		e := s.activeDocument().editor
		e.SetCaret(docview.Pos{Path: []int{0}, Offset: 5}, false)
		e.InsertBreak("page")
	}
	goTo.fill = func(t *testing.T, d *ui.Driver) { semanticType(t, d, i18n.T("ribbon.toolbar.pageNumber"), "2") }
	goTo.confirm = i18n.T("word.review.goTo")
	goTo.cancel = i18n.T("shell.commands.close")
	goTo.checkUI = func(t *testing.T, s *Shell, _ *ui.Driver) {
		semanticEqual(t, "go-to status", s.activeDocument().review.message, "已到第 2 页")
	}
	return []ribbonSemanticCase{find, goTo}
}

func xlsSemanticViews() []ribbonSemanticCase {
	find := semanticCase("home", "查找", "查找")
	find.fill = func(t *testing.T, d *ui.Driver) { semanticType(t, d, i18n.T("ribbon.toolbar.find"), "Pear") }
	find.confirm = i18n.T("pdf.find.next")
	find.cancel = i18n.T("shell.commands.close")
	find.checkUI = func(t *testing.T, s *Shell, _ *ui.Driver) {
		x := s.activeXLS()
		_, v := x.current()
		semanticEqual(t, "search selects A3", sheet.FormatRef(v.Active()), "A3")
		semanticEqual(t, "found a match", x.find.matched, true)
	}
	goTo := semanticCase("home", "查找", "定位")
	goTo.fill = func(t *testing.T, d *ui.Driver) { semanticType(t, d, i18n.T("word.review.goTo"), "B3") }
	goTo.confirm = i18n.T("sheet.find.goTo")
	goTo.cancel = i18n.T("shell.commands.close")
	goTo.checkUI = func(t *testing.T, s *Shell, _ *ui.Driver) {
		_, v := s.activeXLS().current()
		semanticEqual(t, "go-to cell", sheet.FormatRef(v.Active()), "B3")
	}
	var cases = []ribbonSemanticCase{find, goTo}
	for _, item := range []struct {
		label, setup string
		preceding    bool
		positions    []sheet.Range
	}{
		{"追踪引用单元格", "C4", true, []sheet.Range{{Start: sheet.Ref{Sheet: "Sheet1", Row: 1, Col: 2}, End: sheet.Ref{Sheet: "Sheet1", Row: 2, Col: 2}}}},
		{"追踪从属单元格", "C2", false, []sheet.Range{xlsRange(3, 2, 3, 2)}},
	} {
		tc := semanticCase("formulas", item.label)
		tc.setup = func(t *testing.T, s *Shell) { xlsSemanticSelect(t, s, item.setup) }
		tc.fill = func(*testing.T, *ui.Driver) {}
		tc.confirm = i18n.T("shell.commands.close")
		tc.cancel = tc.confirm
		tc.checkUI = func(t *testing.T, s *Shell, _ *ui.Driver) {
			_, v := s.activeXLS().current()
			actual := v.dependentTrace
			if item.preceding {
				actual = v.precedentTrace
			}
			limits := func(r sheet.Range) [4]int {
				top, left, bottom, right := r.Limits()
				return [4]int{top, left, bottom, right}
			}
			if !slices.EqualFunc(actual, item.positions, func(a, b sheet.Range) bool { return limits(a) == limits(b) }) {
				t.Errorf("trace addresses = %v, want %v", actual, item.positions)
			}
		}
		cases = append(cases, tc)
	}
	return cases
}

func pptSemanticViews() []ribbonSemanticCase {
	find := semanticCase("home", "查找", "查找")
	find.setup = func(_ *testing.T, s *Shell) {
		s.activePPT().p.Slides[1].AddShape(&pptx.SpShape{Name: "Audit result", Text: &dml.TextBody{Paras: []dml.Para{{Runs: []dml.Run{{Text: "unique search target"}}}}}})
	}
	find.fill = func(t *testing.T, d *ui.Driver) { semanticType(t, d, i18n.T("ribbon.toolbar.find"), "unique search") }
	find.confirm = i18n.T("ribbon.toolbar.next")
	find.checkUI = func(t *testing.T, s *Shell, _ *ui.Driver) {
		v := s.activePPT()
		semanticEqual(t, "target slide index", v.index, 1)
		if len(v.view().Selected) != 1 {
			t.Fatal("matched shape not selected")
		}
		shape, ok := v.view().Shape(v.view().Selected[0]).(*pptx.SpShape)
		if !ok {
			t.Fatal("matched shape not found")
		}
		semanticEqual(t, "selected text", shape.Text.PlainText(), "unique search target")
	}
	return []ribbonSemanticCase{find}
}
