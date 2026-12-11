package shell

import (
	"slices"
	"testing"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
)

func xlsSemanticDataCases() []ribbonSemanticCase {
	var cases []ribbonSemanticCase
	for _, tc := range []ribbonSemanticCase{
		semanticCase("home", "筛选", "筛选"), semanticCase("data", "筛选", "筛选"),
		semanticCase("home", "筛选", "全部显示"), semanticCase("data", "全部显示"),
		semanticCase("home", "筛选", "重新应用"), semanticCase("data", "重新应用"),
	} {
		reapply := tc.button == "重新应用" || len(tc.path) > 0 && tc.path[0] == "重新应用"
		reset := tc.button == "全部显示" || len(tc.path) > 0 && tc.path[0] == "全部显示"
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			ws := m.book.ActiveSheet()
			row2, row3, row4 := ws.RowVisible(1), ws.RowVisible(2), ws.RowVisible(3)
			switch {
			case reapply:
				semanticEqual(t, "row visibility", [3]bool{row2, row3, row4}, [3]bool{true, false, true})
			case reset:
				semanticEqual(t, "all rows visible", [3]bool{row2, row3, row4}, [3]bool{true, true, true})
			default:
				rng, active := ws.FilterRange()
				top, left, bottom, right := rng.Limits()
				semanticEqual(t, "filter active", active, true)
				semanticEqual(t, "filter rectangle", [4]int{top, left, bottom, right}, [4]int{0, 0, 3, 2})
			}
		}
		cases = append(cases, tc)
	}
	for _, item := range []struct {
		button, leaf string
		rows, remove bool
	}{
		{"创建组", "行", true, false}, {"创建组", "列", false, false},
		{"取消组合", "行", true, true}, {"取消组合", "列", false, true}, {"取消组合", "清除分级显示", true, true},
		{"展开", "", true, false}, {"折叠", "", true, false},
	} {
		tc := semanticCase("data", item.button)
		if item.leaf != "" {
			tc.path = []string{item.leaf}
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			ws := m.book.ActiveSheet()
			groups := ws.OutlineGroups(item.rows)
			if item.remove {
				semanticEqual(t, "selected groups removed", len(groups), 0)
			} else {
				if len(groups) != 1 {
					t.Fatalf("outline groups = %+v", groups)
				}
				group := groups[0]
				expected := [2]int{0, 3}
				if !item.rows {
					expected = [2]int{0, 2}
				}
				if item.button == "展开" || item.button == "折叠" {
					expected = [2]int{1, 2}
				}
				semanticEqual(t, "outline limits", [2]int{group.First, group.Last}, expected)
				semanticEqual(t, "collapsed", group.Collapsed, item.button == "折叠")
			}
		}
		cases = append(cases, tc)
	}
	for _, label := range []string{"设置高亮重复项", "清除高亮重复项", "拒绝录入重复项", "清除拒绝录入限制"} {
		tc := semanticCase("data", "重复项", label)
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			ws := m.book.ActiveSheet()
			if label == "设置高亮重复项" || label == "清除高亮重复项" {
				_, _, duplicate := ws.CondStyle(1, 0)
				_, _, unique := ws.CondStyle(2, 0)
				semanticEqual(t, "duplicate highlight", duplicate, label == "设置高亮重复项")
				semanticEqual(t, "unique row stays clear", unique, false)
			} else {
				err := m.book.ValidateInput("Sheet1", sheet.Ref{Row: 2}, sheet.Cell{Value: sheet.Value{Kind: sheet.String, Str: "Apple 中文"}})
				semanticEqual(t, "second occurrence rejected", err != nil, label == "拒绝录入重复项")
			}
		}
		cases = append(cases, tc)
	}
	for _, label := range []string{"合并居中", "合并单元格", "合并内容", "按行合并", "跨列居中", "取消合并单元格", "取消合并并填充"} {
		tc := semanticCase("home", "合并居中", label)
		tc.setup = func(t *testing.T, s *Shell) {
			var ops []sheet.Op
			if label == "取消合并并填充" {
				ops = append(ops, sheet.Merge{Sheet: "Sheet1", Rng: xlsRange(2, 1, 3, 2)})
			}
			xlsSemanticSelect(t, s, "B3:C4", ops...)
			s.activeXLS().recalc(nil)
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			ws := m.book.ActiveSheet()
			cell := ws.Cell(2, 1)
			count := 0
			switch label {
			case "合并居中", "合并单元格", "合并内容":
				count = 1
			case "按行合并":
				count = 2
			}
			merges := 0
			for _, r := range ws.Merges() {
				top, left, bottom, right := r.Limits()
				if left == 1 && right == 2 && top >= 2 && bottom <= 3 {
					merges++
				}
			}
			semanticEqual(t, "merged ranges in selection", merges, count)
			switch label {
			case "合并居中":
				semanticEqual(t, "merge horizontal alignment", m.book.Style(cell.StyleID).HAlign, "center")
			case "跨列居中":
				semanticEqual(t, "non-merged alignment", m.book.Style(cell.StyleID).HAlign, "centerContinuous")
			case "合并内容":
				semanticEqual(t, "top-left cell holds selected values", cell.Value.Str, "5 2 9 5")
			case "取消合并并填充":
				for _, at := range []sheet.Ref{{Row: 2, Col: 2}, {Row: 3, Col: 1}, {Row: 3, Col: 2}} {
					semanticEqual(t, "unmerged copy", ws.Cell(at.Row, at.Col).Value.Num, 5.0)
				}
			}
		}
		cases = append(cases, tc)
	}
	for _, label := range []string{"清除内容", "清除格式"} {
		tc := semanticCase("home", "清除", label)
		tc.setup = func(t *testing.T, s *Shell) {
			xlsSemanticSelect(t, s, "B2", sheet.SetStyle{Sheet: "Sheet1", Rng: xlsRange(1, 1, 1, 1), Patch: sheet.StylePatch{Fill: xlsPtr("123456")}})
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			c := m.book.ActiveSheet().Cell(1, 1)
			if label == "清除内容" {
				semanticEqual(t, "cleared value", c.Value.Kind, sheet.Empty)
				semanticEqual(t, "fill retained", m.book.Style(c.StyleID).Fill, "123456")
			} else {
				semanticEqual(t, "numeric value retained", c.Value.Num, 9.0)
				semanticEqual(t, "fill cleared", m.book.Style(c.StyleID).Fill, "")
			}
		}
		cases = append(cases, tc)
	}
	for _, label := range []string{"本机图片…", "批量插入图片…"} {
		tc := semanticCase("insert", "图片", label)
		tc.setup = func(t *testing.T, s *Shell) { xlsSemanticSelect(t, s, "E2") }
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			items := m.book.DrawingObjects("Sheet1")
			if len(items) != 1 {
				t.Fatalf("inserted drawings = %v", items)
			}
			semanticEqual(t, "picture anchor", sheet.FormatRef(sheet.Ref{Row: items[0].Anchor.Row, Col: items[0].Anchor.Col}), "E2")
		}
		cases = append(cases, tc)
	}
	for _, tc := range []ribbonSemanticCase{semanticCase("insert", "批注"), semanticCase("review", "新建批注")} {
		tc.setup = func(t *testing.T, s *Shell) { xlsSemanticSelect(t, s, "E2") }
		tc.fill = func(t *testing.T, d *ui.Driver) {
			semanticType(t, d, i18n.T("ribbon.toolbar.comment"), "Audit sheet note")
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			semanticEqual(t, "note body", m.book.SheetNote("Sheet1", sheet.Ref{Row: 1, Col: 4}), "Audit sheet note")
		}
		cases = append(cases, tc)
	}
	notes := semanticCase("review", "删除批注")
	notes.check = func(t *testing.T, m ribbonSemanticModel) {
		semanticEqual(t, "target note removed", len(m.book.SheetNotes("Sheet1")), 0)
	}
	cases = append(cases, notes)
	sort := semanticCase("home", "排序", "自定义排序…")
	sort.fill = func(t *testing.T, d *ui.Driver) {
		click(t, d, a11y.RoleCombobox, i18n.T("sheet.data.column2"))
		click(t, d, a11y.RoleOption, "Price")
		click(t, d, a11y.RoleCombobox, i18n.T("sheet.data.order"))
		click(t, d, a11y.RoleOption, i18n.T("sheet.data.ascending"))
	}
	sort.check = func(t *testing.T, m ribbonSemanticModel) {
		ws := m.book.ActiveSheet()
		got := []float64{ws.Cell(1, 1).Value.Num, ws.Cell(2, 1).Value.Num, ws.Cell(3, 1).Value.Num}
		semanticEqual(t, "custom order", slices.Equal(got, []float64{5, 9, 9}), true)
	}
	for _, tab := range []string{"home", "data"} {
		tcase := sort
		tcase.tab = "ribbon.tab." + tab
		cases = append(cases, tcase)
	}
	return cases
}
