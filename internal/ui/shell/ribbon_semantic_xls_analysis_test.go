package shell

import (
	"slices"
	"testing"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
)

func xlsSemanticAnalysisCases() []ribbonSemanticCase {
	var cases []ribbonSemanticCase
	number := func(n float64) sheet.Cell { return sheet.Cell{Value: sheet.Value{Kind: sheet.Number, Num: n}} }
	text := func(s string) sheet.Cell { return sheet.Cell{Value: sheet.Value{Kind: sheet.String, Str: s}} }
	for _, tab := range []string{"home", "data"} {
		for _, name := range []string{"高级筛选", "高级筛选效果"} {
			tc := semanticCase(tab, "筛选", name)
			preview := name == "高级筛选效果"
			tc.setup = func(t *testing.T, s *Shell) {
				xlsSemanticSelect(t, s, "A1:C4",
					sheet.SetCells{Sheet: "Sheet1", At: sheet.Ref{Col: 4}, Cells: [][]sheet.Cell{{text("Product")}, {text("Pear")}}})
			}
			tc.fill = func(t *testing.T, d *ui.Driver) {
				semanticType(t, d, i18n.T("sheet.parity.source"), "A1:C4")
				semanticType(t, d, i18n.T("sheet.dropdown.criteriaRange"), "E1:E2")
			}
			if preview {
				tc.confirm = i18n.T("sheet.m6.preview")
				tc.checkUI = func(t *testing.T, s *Shell, _ *ui.Driver) {
					semanticEqual(t, "preview match count", s.activeXLS().advanced.filterTools.preview, i18n.T("sheet.dropdown.filterMatches", "count", "1"))
				}
			} else {
				tc.check = func(t *testing.T, m ribbonSemanticModel) {
					ws := m.book.ActiveSheet()
					semanticEqual(t, "criteria matches only Pear", [3]bool{ws.RowVisible(1), ws.RowVisible(2), ws.RowVisible(3)}, [3]bool{false, true, false})
				}
			}
			cases = append(cases, tc)
		}
	}
	list := semanticCase("data", "下拉列表")
	list.setup = func(t *testing.T, s *Shell) { xlsSemanticSelect(t, s, "E2") }
	list.fill = func(t *testing.T, d *ui.Driver) {
		for _, v := range []string{"Open", "Closed"} {
			semanticType(t, d, "列表项", v)
			click(t, d, a11y.RoleButton, "添加")
		}
	}
	list.check = func(t *testing.T, m ribbonSemanticModel) {
		choices, err := m.book.ValidationChoices("Sheet1", sheet.Ref{Row: 1, Col: 4})
		if err != nil {
			t.Fatal(err)
		}
		semanticEqual(t, "list validation entries", slices.Equal(choices, []string{"Open", "Closed"}), true)
	}
	cases = append(cases, list)
	outline := semanticCase("data", "设置", "分级设置…")
	outline.fill = func(t *testing.T, d *ui.Driver) {
		click(t, d, a11y.RoleCheckbox, i18n.T("sheet.parity.subtotalBelow"))
		click(t, d, a11y.RoleCheckbox, i18n.T("sheet.dropdown.summaryRight"))
	}
	outline.check = func(t *testing.T, m ribbonSemanticModel) {
		semanticEqual(t, "summary above and left", m.book.ActiveSheet().OutlineSummary(), sheet.OutlineSummary{})
	}
	cases = append(cases, outline)
	count := semanticCase("data", "重复项", "统计重复次数")
	count.fill = func(*testing.T, *ui.Driver) {}
	count.confirm = i18n.T("shell.commands.close")
	count.cancel = count.confirm
	count.checkUI = func(t *testing.T, s *Shell, _ *ui.Driver) {
		r := s.activeXLS().advanced.duplicateCounts.counts
		if len(r) == 0 {
			t.Fatal("duplicate counts missing")
		}
		if !slices.ContainsFunc(r, func(v sheet.DuplicateCount) bool { return v.Count == 2 && v.Value.Str == "Apple 中文" }) {
			t.Fatalf("expected Apple count of 2, got %+v", r)
		}
	}
	cases = append(cases, count)
	for _, tc := range []ribbonSemanticCase{semanticCase("data", "重复项", "删除重复项"), semanticCase("tools", "删除重复项")} {
		tc.setup = func(t *testing.T, s *Shell) {
			xlsSemanticSelect(t, s, "A1:A4")
		}
		tc.fill = func(*testing.T, *ui.Driver) {}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			ws := m.book.ActiveSheet()
			for i, want := range []string{"Product", "Apple 中文", "Pear", ""} {
				semanticEqual(t, "deduplicated cell", ws.Cell(i, 0).Value.Str, want)
			}
		}
		cases = append(cases, tc)
	}
	sub := semanticCase("data", "分类汇总")
	sub.setup = func(t *testing.T, s *Shell) {
		xlsSemanticSelect(t, s, "E1:F4", sheet.SetCells{Sheet: "Sheet1", At: sheet.Ref{Col: 4},
			Cells: [][]sheet.Cell{{text("Group"), text("Sales")}, {text("A"), number(3)}, {text("A"), number(4)}, {text("B"), number(2)}}})
	}
	sub.fill = func(*testing.T, *ui.Driver) {}
	sub.check = func(t *testing.T, m ribbonSemanticModel) {
		cell := m.book.ActiveSheet().Cell(3, 5)
		semanticEqual(t, "subtotal formula", cell.Formula, "SUBTOTAL(9,F2:F3)")
		semanticEqual(t, "subtotal value", cell.Value.Num, 7.0)
	}
	cases = append(cases, sub)
	return cases
}
