package shell

import (
	"testing"

	"onepage-office/internal/core/sheet"
)

func xlsSemanticEditCases() []ribbonSemanticCase {
	var cases []ribbonSemanticCase
	style := func(m ribbonSemanticModel, row, col int) sheet.Style {
		return m.book.Style(m.book.ActiveSheet().Cell(row, col).StyleID)
	}
	for _, entry := range []struct {
		button, label, rgb string
	}{
		{"填充颜色选项", "无填充颜色", ""}, {"字体颜色选项", "自动", "000000"},
		{"", "黑色", "1F2328"}, {"", "白色", "FFFFFF"}, {"", "绿色", "1F9D55"}, {"", "蓝色", "2B6CF0"},
		{"", "红色", "E5484D"}, {"", "黄色", "FFC800"}, {"", "橙色", "E8590C"}, {"", "紫色", "7C5CFF"},
		{"", "浅绿色", "E9F5EE"},
	} {
		buttons := []string{"填充颜色选项", "字体颜色选项"}
		if entry.button != "" {
			buttons = []string{entry.button}
		}
		for _, button := range buttons {
			tc := semanticCase("home", button, entry.label)
			tc.setup = func(t *testing.T, s *Shell) {
				color := "112233"
				xlsSemanticSelect(t, s, "B2:C3", sheet.SetStyle{Sheet: "Sheet1", Rng: xlsRange(1, 1, 2, 2),
					Patch: sheet.StylePatch{Fill: &color, FontColor: &color}})
			}
			tc.check = func(t *testing.T, m ribbonSemanticModel) {
				for _, at := range []sheet.Ref{{Row: 1, Col: 1}, {Row: 2, Col: 2}} {
					st := style(m, at.Row, at.Col)
					if button == "填充颜色选项" {
						semanticEqual(t, "fill", st.Fill, entry.rgb)
						semanticEqual(t, "unrelated font color", st.Font.Color, "112233")
					} else {
						semanticEqual(t, "font color", st.Font.Color, entry.rgb)
						semanticEqual(t, "unrelated fill", st.Fill, "112233")
					}
				}
			}
			cases = append(cases, tc)
		}
	}
	for _, entry := range []struct{ label, code string }{
		{"单下划线", "single"}, {"双下划线", "double"}, {"双会计下划线", "doubleAccounting"},
	} {
		tc := semanticCase("home", "下划线选项", entry.label)
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			semanticEqual(t, "underline", style(m, 1, 1).Font.Underline, entry.code)
		}
		cases = append(cases, tc)
	}
	for _, entry := range []struct {
		label string
		angle int
	}{
		{"横排文字", 0}, {"逆时针倾斜", 45}, {"顺时针倾斜", 135}, {"竖排文字", 255}, {"向上旋转文字", 90}, {"向下旋转文字", 180},
	} {
		tc := semanticCase("home", "文字方向", entry.label)
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			semanticEqual(t, "rotation", style(m, 1, 1).TextRotation, entry.angle)
		}
		cases = append(cases, tc)
	}
	for _, entry := range []struct{ label, format string }{
		{"常规", "General"}, {"数值", "#,##0.00"}, {"货币", "¥#,##0.00"}, {"会计专用", "¥ #,##0.00"},
		{"百分比", "0.0%"}, {"科学记数", "0.00E+00"}, {"日期", "yyyy/m/d"}, {"文本", "@"},
	} {
		tc := semanticCase("home", "数字格式", entry.label)
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			got := style(m, 1, 1).NumFmt
			if got == "" {
				got = "General"
			}
			semanticEqual(t, "number format", got, entry.format)
			semanticEqual(t, "underlying number", m.book.ActiveSheet().Cell(1, 1).Value.Num, 9.0)
		}
		cases = append(cases, tc)
	}

	for _, leaf := range []string{"在上方插入行", "在下方插入行", "在左侧插入列", "在右侧插入列", "删除行", "删除列"} {
		parent := "插入单元格…"
		if leaf == "删除行" || leaf == "删除列" {
			parent = "删除单元格…"
		}
		tc := semanticCase("home", "行和列", parent, leaf)
		tc.setup = func(t *testing.T, s *Shell) { xlsSemanticSelect(t, s, "B2") }
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			ws := m.book.ActiveSheet()
			rows, cols := ws.Bounds()
			value := func(r, c int) sheet.Value { return ws.Cell(r, c).Value }
			switch leaf {
			case "在上方插入行":
				semanticEqual(t, "row count", rows, 5)
				semanticEqual(t, "inserted B2", value(1, 1).Kind, sheet.Empty)
				semanticEqual(t, "moved price", value(2, 1).Num, 9.0)
			case "在下方插入行":
				semanticEqual(t, "row count", rows, 5)
				semanticEqual(t, "inserted B3", value(2, 1).Kind, sheet.Empty)
				semanticEqual(t, "moved price", value(3, 1).Num, 5.0)
			case "在左侧插入列":
				semanticEqual(t, "column count", cols, 4)
				semanticEqual(t, "inserted B2", value(1, 1).Kind, sheet.Empty)
				semanticEqual(t, "moved price", value(1, 2).Num, 9.0)
			case "在右侧插入列":
				semanticEqual(t, "column count", cols, 4)
				semanticEqual(t, "inserted C2", value(1, 2).Kind, sheet.Empty)
				semanticEqual(t, "moved count", value(1, 3).Num, 3.0)
			case "删除行":
				semanticEqual(t, "row count", rows, 3)
				semanticEqual(t, "next row moved", value(1, 0).Str, "Pear")
			case "删除列":
				semanticEqual(t, "column count", cols, 2)
				semanticEqual(t, "next column moved", value(0, 1).Str, "Count")
			}
		}
		cases = append(cases, tc)
	}

	for _, item := range []struct {
		label, fn string
		number    float64
	}{
		{"求和", "SUM", 23}, {"平均值", "AVERAGE", 23.0 / 3}, {"计数", "COUNT", 3}, {"最大值", "MAX", 9}, {"最小值", "MIN", 5},
	} {
		for _, tab := range []string{"home", "formulas"} {
			button := "求和"
			if tab == "formulas" {
				button = "自动求和"
			}
			tc := semanticCase(tab, button, item.label)
			tc.setup = func(t *testing.T, s *Shell) { xlsSemanticSelect(t, s, "B2:B4") }
			tc.check = func(t *testing.T, m ribbonSemanticModel) {
				cell := m.book.ActiveSheet().Cell(4, 1)
				semanticEqual(t, "formula address", cell.Formula, item.fn+"(B2:B4)")
				semanticNear(t, "formula value", cell.Value.Num, item.number)
			}
			cases = append(cases, tc)
		}
	}

	for _, item := range []struct {
		label         string
		first, middle [4]int
	}{
		{"所有框线", [4]int{1, 1, 1, 1}, [4]int{1, 1, 1, 1}},
		{"外侧框线", [4]int{1, 0, 1, 0}, [4]int{}},
		{"粗外侧框线", [4]int{2, 0, 2, 0}, [4]int{}},
		{"内部框线", [4]int{0, 1, 0, 1}, [4]int{1, 1, 1, 1}},
		{"上框线", [4]int{0, 0, 1, 0}, [4]int{}},
		{"下框线", [4]int{}, [4]int{}},
		{"粗下框线", [4]int{}, [4]int{}},
		{"左框线", [4]int{1, 0, 0, 0}, [4]int{}},
		{"右框线", [4]int{}, [4]int{}},
		{"无框线", [4]int{}, [4]int{}},
	} {
		tc := semanticCase("home", "边框选项", item.label)
		tc.setup = func(t *testing.T, s *Shell) { xlsSemanticSelect(t, s, "A1:C3") }
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			codes := func(row, col int) (out [4]int) {
				for i, b := range style(m, row, col).Border {
					out[i] = b.Style
				}
				return out
			}
			semanticEqual(t, "top-left border", codes(0, 0), item.first)
			semanticEqual(t, "interior border", codes(1, 1), item.middle)
			switch item.label {
			case "下框线":
				semanticEqual(t, "bottom edge", codes(2, 1), [4]int{0, 0, 0, 1})
			case "粗下框线":
				semanticEqual(t, "thick bottom edge", codes(2, 1), [4]int{0, 0, 0, 2})
			case "右框线":
				semanticEqual(t, "right edge", codes(1, 2), [4]int{0, 1, 0, 0})
			}
		}
		cases = append(cases, tc)
	}
	return cases
}
