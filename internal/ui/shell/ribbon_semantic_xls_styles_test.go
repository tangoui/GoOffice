package shell

import (
	"slices"
	"testing"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/input"

	"onepage-office/internal/core/chart"
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
)

func xlsSemanticStyles() []ribbonSemanticCase {
	var cases []ribbonSemanticCase
	for _, item := range []struct{ label, hex string }{
		{"绿色", "1F9D55"}, {"蓝色", "2B6CF0"}, {"红色", "E5484D"}, {"橙色", "E8590C"}, {"黄色", "F5C46B"}, {"紫色", "7C5CFF"}, {"无颜色", ""},
	} {
		tc := semanticCase("home", "工作表", "工作表标签颜色", item.label)
		tc.setup = func(t *testing.T, s *Shell) {
			xlsSemanticSelect(t, s, "A1", sheet.SetTabColor{Sheet: "Sheet1", RGB: "123456"})
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			semanticEqual(t, "worksheet tab color", m.book.TabColor("Sheet1"), item.hex)
		}
		cases = append(cases, tc)
	}
	for _, label := range []string{"插入工作表", "创建副本", "重命名"} {
		tc := semanticCase("home", "工作表", label)
		if label == "重命名" {
			tc.fill = func(t *testing.T, d *ui.Driver) { semanticType(t, d, i18n.T("sheet.renameWorksheet"), "Audit") }
			tc.submit = func(_ *testing.T, d *ui.Driver, apply bool) {
				key := input.KeyEscape
				if apply {
					key = input.KeyEnter
				}
				d.Key(key, 0)
			}
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			switch label {
			case "重命名":
				semanticEqual(t, "renamed", m.book.Sheets()[0].Name(), "Audit")
			case "插入工作表", "创建副本":
				worksheets := m.book.Sheets()
				if len(worksheets) != 2 {
					t.Fatalf("worksheets = %d", len(worksheets))
				}
				semanticEqual(t, "source sheet retained", worksheets[0].Name(), "Sheet1")
				expected := ""
				if label == "创建副本" {
					expected = "Product"
				}
				semanticEqual(t, "new sheet content", worksheets[1].Cell(0, 0).Value.Str, expected)
			}
		}
		cases = append(cases, tc)
	}
	for _, item := range []struct {
		label  string
		kind   chart.Kind
		direct bool
	}{
		{"柱形图", chart.Column, true}, {"折线图", chart.Line, true}, {"饼图", chart.Pie, true}, {"条形图", chart.Bar, false}, {"圆环图", chart.Doughnut, false},
	} {
		for _, button := range []string{item.label, "更多图表"} {
			if button == item.label && !item.direct {
				continue
			}
			tc := semanticCase("insert", button)
			if button == "更多图表" {
				tc.path = []string{item.label}
			}
			tc.setup = func(t *testing.T, s *Shell) { xlsSemanticSelect(t, s, "A1:B4") }
			tc.check = func(t *testing.T, m ribbonSemanticModel) {
				charts := m.book.Charts("Sheet1")
				if len(charts) != 1 {
					t.Fatalf("charts = %v", charts)
				}
				ch := charts[0]
				semanticEqual(t, "chart kind", ch.Model.Kind, item.kind)
				if len(ch.Model.Series) != 1 {
					t.Fatalf("series = %v", ch.Model.Series)
				}
				semanticEqual(t, "series values", slices.Equal(ch.Model.Series[0].Values, []float64{9, 5, 9}), true)
			}
			cases = append(cases, tc)
		}
	}
	for _, item := range []struct{ label, hex string }{
		{"蓝色", "5B9BD5"}, {"绿色", "63BE7B"}, {"红色", "F8696B"}, {"橙色", "FFB628"}, {"浅蓝", "008AEF"}, {"紫色", "D6007B"},
	} {
		tc := semanticCase("home", "条件格式", "数据条", item.label)
		tc.setup = func(t *testing.T, s *Shell) { xlsSemanticSelect(t, s, "B2:B4") }
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			ws := m.book.ActiveSheet()
			_, bar, ok := ws.CondStyle(1, 1)
			if !ok || bar == nil {
				t.Fatal("data bar missing")
			}
			semanticEqual(t, "bar color", bar.Color, item.hex)
			semanticNear(t, "max value bar", bar.Fraction, 1)
		}
		cases = append(cases, tc)
	}
	for _, entry := range []struct{ label, low, high string }{
		{"绿-黄-红", "F8696B", "63BE7B"}, {"红-黄-绿", "63BE7B", "F8696B"},
		{"绿-白", "FFFFFF", "63BE7B"}, {"红-白", "FFFFFF", "F8696B"}, {"蓝-白-红", "5A8AC6", "E8590C"},
	} {
		tc := semanticCase("home", "条件格式", "色阶", entry.label)
		tc.setup = func(t *testing.T, s *Shell) { xlsSemanticSelect(t, s, "B2:B4") }
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			ws := m.book.ActiveSheet()
			for i, expected := range []string{entry.high, entry.low} {
				patch, _, ok := ws.CondStyle(i+1, 1)
				if !ok || patch.Fill == nil {
					t.Fatal("color scale result missing")
				}
				semanticEqual(t, "scale endpoint color", *patch.Fill, expected)
			}
		}
		cases = append(cases, tc)
	}
	for _, entry := range []struct {
		label string
		icons sheet.IconSet
	}{
		{"▲ ► ▼　 三向箭头", sheet.IconArrows}, {"● ● ●　 三色交通灯", sheet.IconTrafficLights}, {"★ ★ ☆　 三星形", sheet.IconStars},
	} {
		tc := semanticCase("home", "条件格式", "图标集", entry.label)
		tc.setup = func(t *testing.T, s *Shell) { xlsSemanticSelect(t, s, "B2:B4") }
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			ws := m.book.ActiveSheet()
			for i, want := range []int{2, 0, 2} {
				icon := ws.ConditionalIconAt(i+1, 1)
				semanticEqual(t, "icon set", icon.Set, entry.icons)
				semanticEqual(t, "rank icon", icon.Level, want)
			}
		}
		cases = append(cases, tc)
	}
	for _, label := range []string{"高于平均值", "低于平均值"} {
		tc := semanticCase("home", "条件格式", "项目选取规则", label)
		tc.setup = func(t *testing.T, s *Shell) { xlsSemanticSelect(t, s, "B2:B4") }
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			ws := m.book.ActiveSheet()
			for j, above := range []bool{true, false, true} {
				_, _, ok := ws.CondStyle(j+1, 1)
				semanticEqual(t, "average comparison", ok, above == (label == "高于平均值"))
			}
		}
		cases = append(cases, tc)
	}
	for _, label := range []string{"清除所选单元格的规则", "清除整个工作表的规则"} {
		tc := semanticCase("home", "条件格式", "清除规则", label)
		regions := []sheet.Range{xlsRange(1, 1, 3, 1), xlsRange(1, 2, 3, 2)}
		tc.setup = func(t *testing.T, s *Shell) {
			rule := sheet.CondRule{Kind: sheet.CondGreater, First: sheet.Value{Kind: sheet.Number, Num: 1}, Style: sheet.StylePatch{Fill: xlsPtr("123456")}}
			xlsSemanticSelect(t, s, "B2:B4", sheet.ClearCondFmt{Sheet: "Sheet1"}, sheet.AddCondFmt{Sheet: "Sheet1", Rng: regions[0], Rule: rule}, sheet.AddCondFmt{Sheet: "Sheet1", Rng: regions[1], Rule: rule})
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			want := 0
			if label == "清除所选单元格的规则" {
				want = 1
			}
			semanticEqual(t, "remaining condition ranges", len(m.book.ActiveSheet().ConditionalRanges()), want)
			_, _, ok := m.book.ActiveSheet().CondStyle(1, 1)
			semanticEqual(t, "selected condition cleared", ok, false)
		}
		cases = append(cases, tc)
	}
	for _, item := range []struct {
		group, label, field, value string
		expected                   [3]bool
	}{
		{"突出显示单元格规则", "文本包含…", "sheet.advanced.values", "Apple", [3]bool{true, false, true}},
		{"突出显示单元格规则", "重复值", "", "", [3]bool{true, false, true}},
		{"项目选取规则", "前 10 项…", "sheet.condition.numberOfItems", "1", [3]bool{false, false, true}},
		{"项目选取规则", "前 10%…", "ribbon.toolbar.percentage", "25", [3]bool{false, false, true}},
		{"项目选取规则", "后 10 项…", "sheet.condition.numberOfItems", "1", [3]bool{true, false, false}},
		{"项目选取规则", "后 10%…", "ribbon.toolbar.percentage", "25", [3]bool{true, false, false}},
		{"", "新建规则…", "sheet.advanced.values", "30", [3]bool{false, true, true}},
	} {
		tc := semanticCase("home", "条件格式", item.label)
		if item.group != "" {
			tc.path = []string{item.group, item.label}
		}
		col := 4
		if item.group == "突出显示单元格规则" {
			col = 0
		}
		tc.setup = func(t *testing.T, s *Shell) {
			if col == 0 {
				xlsSemanticSelect(t, s, "A2:A4")
				return
			}
			values := [][]sheet.Cell{{{Value: sheet.Value{Kind: sheet.Number, Num: 20}}}, {{Value: sheet.Value{Kind: sheet.Number, Num: 50}}}, {{Value: sheet.Value{Kind: sheet.Number, Num: 70}}}}
			xlsSemanticSelect(t, s, "E2:E4", sheet.SetCells{Sheet: "Sheet1", At: sheet.Ref{Row: 1, Col: 4}, Cells: values})
		}
		tc.fill = func(t *testing.T, d *ui.Driver) {
			if item.field != "" {
				semanticType(t, d, i18n.T(item.field), item.value)
			}
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			ws := m.book.ActiveSheet()
			semanticEqual(t, "one conditional rule", len(ws.ConditionalRanges()), 1)
			for i, want := range item.expected {
				_, _, got := ws.CondStyle(i+1, col)
				semanticEqual(t, "rule match", got, want)
			}
		}
		cases = append(cases, tc)
	}

	return cases
}
