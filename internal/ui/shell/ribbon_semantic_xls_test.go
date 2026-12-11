package shell

import (
	"fmt"
	"slices"
	"strconv"
	"testing"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/sheet"
)

func TestRibbonSemantic_XLS(t *testing.T) {
	cases := append(xlsSemanticDialogs(), xlsSemanticDirect()...)
	cases = append(cases, xlsSemanticFormulas()...)
	cases = append(cases, xlsSemanticEditCases()...)
	cases = append(cases, xlsSemanticOutputCases()...)
	cases = append(cases, xlsSemanticDataDialogs()...)
	cases = append(cases, xlsSemanticViews()...)
	cases = append(cases, xlsSemanticStyles()...)
	cases = append(cases, xlsSemanticDataCases()...)
	cases = append(cases, xlsSemanticClipboardCases()...)
	cases = append(cases, xlsSemanticThemeCases()...)
	cases = append(cases, xlsSemanticFormatDialogCases()...)
	cases = append(cases, xlsSemanticRemainingCases()...)
	cases = append(cases, xlsSemanticAnalysisCases()...)
	cases = append(cases, xlsSemanticReportCases()...)
	cases = append(cases, xlsSemanticWorkflowCases()...)
	cases = append(cases, xlsSemanticBatchCases()...)
	cases = append(cases, xlsSemanticImportCases()...)
	cases = append(cases, xlsSemanticToolsCases()...)
	runRibbonSemantic(t, kind.XLS, append(cases, semanticMacroCase("view", "宏管理器"), semanticMacroCase("tools", "宏管理器")))
}

func xlsSemanticSelect(t *testing.T, s *Shell, address string, ops ...sheet.Op) {
	t.Helper()
	x := s.activeXLS()
	if len(ops) > 0 {
		if err := x.mutate(ops...); err != nil {
			t.Fatal(err)
		}
	}
	ws, v := x.current()
	if err := v.GoTo(ws, address); err != nil {
		t.Fatal(err)
	}
	x.updateSelection()
}

func xlsSemanticDialogs() []ribbonSemanticCase {
	var cases []ribbonSemanticCase
	for _, item := range []struct {
		label, field, value string
		scalar              func(*sheet.Sheet) float64
		want                float64
	}{
		{"行高…", "sheet.size.rowHeightPt", "30", func(ws *sheet.Sheet) float64 { return ws.RowHeight(1) }, 30},
		{"列宽…", "sheet.size.columnWidthCharacters", "18", func(ws *sheet.Sheet) float64 { return ws.ColWidth(1) }, 18},
		{"标准列宽…", "sheet.size.columnWidthCharacters", "19", (*sheet.Sheet).DefaultColumnWidth, 19},
	} {
		tc := semanticCase("home", "行和列", item.label)
		tc.setup = func(t *testing.T, s *Shell) { xlsSemanticSelect(t, s, "B2") }
		tc.fill = func(t *testing.T, d *ui.Driver) { semanticType(t, d, i18n.T(item.field), item.value) }
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			semanticEqual(t, item.label, item.scalar(m.book.ActiveSheet()), item.want)
		}
		cases = append(cases, tc)
	}
	for _, tc := range []ribbonSemanticCase{
		semanticCase("formulas", "名称管理器", "名称管理器…"),
		semanticCase("formulas", "定义名称"),
	} {
		manager := len(tc.path) > 0
		tc.fill = func(t *testing.T, d *ui.Driver) {
			if manager {
				semanticDialogButton(t, d, i18n.T("sheet.advancednames.newName"))
			}
			semanticType(t, d, i18n.T("shell.properties.name"), "AuditTotal")
			semanticType(t, d, i18n.T("sheet.advancednames.refersTo"), "Sheet1!$B$2:$B$4")
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			semanticEqual(t, "defined name", slices.ContainsFunc(m.book.DefinedNames(), func(n sheet.DefinedName) bool {
				return n.Name == "AuditTotal" && n.Ref == "Sheet1!$B$2:$B$4"
			}), true)
		}
		cases = append(cases, tc)
	}
	for _, label := range []string{"分列", "高级分列", "智能分列"} {
		tc := semanticCase("data", "分列", label)
		source := "a,\"b,c\",004"
		expected := []string{"a", "b,c", "004"}
		if label == "高级分列" {
			source, expected = "ABC004TAIL", []string{"ABC", "004", "TAIL"}
		}
		tc.setup = func(t *testing.T, s *Shell) {
			xlsSemanticSelect(t, s, "E2", sheet.SetCells{Sheet: "Sheet1", At: sheet.Ref{Row: 1, Col: 4}, Cells: [][]sheet.Cell{{{Value: sheet.Value{Kind: sheet.String, Str: source}}}}})
		}
		if label != "智能分列" {
			tc.fill = func(t *testing.T, d *ui.Driver) {
				if label == "高级分列" {
					semanticType(t, d, i18n.T("sheet.m6.widths"), "3,3")
				} else {
					click(t, d, a11y.RoleCombobox, i18n.T("sheet.m6.delimiter"))
					click(t, d, a11y.RoleOption, i18n.T("sheet.m6.comma"))
				}
			}
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			for i, want := range expected {
				v := m.book.ActiveSheet().Cell(1, 4+i).Value
				semanticEqual(t, "split text", v, sheet.Value{Kind: sheet.String, Str: want})
			}
		}
		cases = append(cases, tc)
	}
	for _, item := range []struct {
		label, low, high string
		want             [3]bool
	}{
		{"大于…", "50", "", [3]bool{false, false, true}},
		{"小于…", "50", "", [3]bool{true, false, false}},
		{"介于…", "20", "50", [3]bool{true, true, false}},
		{"等于…", "50", "", [3]bool{false, true, false}},
	} {
		tc := semanticCase("home", "条件格式", "突出显示单元格规则", item.label)
		tc.setup = func(t *testing.T, s *Shell) {
			xlsSemanticSelect(t, s, "E2:E4", sheet.SetCells{Sheet: "Sheet1", At: sheet.Ref{Row: 1, Col: 4}, Cells: [][]sheet.Cell{
				{{Value: sheet.Value{Kind: sheet.Number, Num: 20}}},
				{{Value: sheet.Value{Kind: sheet.Number, Num: 50}}},
				{{Value: sheet.Value{Kind: sheet.Number, Num: 70}}},
			}})
		}
		tc.fill = func(t *testing.T, d *ui.Driver) {
			semanticType(t, d, i18n.T("sheet.advanced.values"), item.low)
			if item.high != "" {
				semanticType(t, d, i18n.T("sheet.advancedvalidation.maximum"), item.high)
			}
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			ws := m.book.ActiveSheet()
			semanticEqual(t, "rule count", len(ws.ConditionalRanges()), 1)
			for r, want := range item.want {
				style, _, got := ws.CondStyle(r+1, 4)
				semanticEqual(t, "rule match", got, want)
				if want && got {
					if style.Fill == nil || *style.Fill != "FFC7CE" {
						t.Error("matched rule has wrong fill")
					}
				}
			}
		}
		cases = append(cases, tc)
	}
	for _, item := range []struct {
		button, option string
		margin, scale  bool
	}{
		{"页边距", "自定义页边距…", true, false},
		{"打印缩放", "自定义缩放…", false, true},
		{"页面设置…", "页面设置…", true, true},
	} {
		tc := semanticCase("page", item.button, item.option)
		tc.fill = func(t *testing.T, d *ui.Driver) {
			if item.margin {
				for _, field := range []struct{ key, value string }{{"left", "0.42"}, {"right", "0.37"}, {"top", "0.61"}, {"bottom", "0.53"}} {
					semanticType(t, d, i18n.T("word.view."+field.key), field.value)
				}
			}
			if item.scale {
				semanticType(t, d, i18n.T("sheet.dropdown.scalePercent"), "137")
			}
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			p := m.book.ActiveSheet().PrintSettings()
			if item.margin {
				semanticEqual(t, "margins", p.Margins, sheet.PrintMargins{Left: .42, Right: .37, Top: .61, Bottom: .53})
			}
			if item.scale {
				semanticEqual(t, "scale", p.Scale, 137)
				semanticEqual(t, "fit", p.Fit, false)
			}
		}
		cases = append(cases, tc)
	}
	tc := semanticCase("home", "查找", "替换")
	tc.confirm, tc.cancel = "全部替换", "关闭"
	tc.fill = func(t *testing.T, d *ui.Driver) {
		semanticType(t, d, i18n.T("word.review.replace"), "Apple")
		semanticType(t, d, i18n.T("word.spelling.replaceWith"), "Plum")
	}
	tc.check = func(t *testing.T, m ribbonSemanticModel) {
		for i, want := range []string{"Product", "Plum 中文", "Pear", "Plum 中文"} {
			semanticEqual(t, "product", m.book.ActiveSheet().Cell(i, 0).Value.Str, want)
		}
	}
	return append(cases, tc)
}

func xlsSemanticDirect() []ribbonSemanticCase {
	var cases []ribbonSemanticCase
	style := func(m ribbonSemanticModel, row, col int) sheet.Style {
		return m.book.Style(m.book.ActiveSheet().Cell(row, col).StyleID)
	}
	for _, item := range []struct {
		label string
		check func(*testing.T, sheet.Style)
	}{
		{"加粗", func(t *testing.T, s sheet.Style) { semanticEqual(t, "bold", s.Font.Bold, true) }},
		{"倾斜", func(t *testing.T, s sheet.Style) { semanticEqual(t, "italic", s.Font.Italic, true) }},
		{"下划线", func(t *testing.T, s sheet.Style) { semanticEqual(t, "underline", s.Font.Underline, "single") }},
		{"删除线", func(t *testing.T, s sheet.Style) { semanticEqual(t, "strike", s.Font.Strike, true) }},
		{"自动换行", func(t *testing.T, s sheet.Style) { semanticEqual(t, "wrap", s.Wrap, true) }},
	} {
		tc := semanticCase("home", item.label)
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			item.check(t, style(m, 0, 0))
			item.check(t, style(m, 3, 2))
		}
		cases = append(cases, tc)
	}
	for _, item := range []struct {
		label, align string
		vertical     bool
	}{
		{"左对齐", "left", false}, {"居中", "center", false}, {"右对齐", "right", false},
		{"顶端对齐", "top", true}, {"垂直居中", "center", true}, {"底端对齐", "bottom", true},
	} {
		tc := semanticCase("home", item.label)
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			s := style(m, 1, 1)
			got := s.HAlign
			if item.vertical {
				got = s.VAlign
			}
			semanticEqual(t, "alignment", got, item.align)
		}
		cases = append(cases, tc)
	}
	for _, font := range []string{"微软雅黑", "宋体", "等线", "黑体", "楷体", "Arial", "Times New Roman"} {
		tc := semanticCase("home", "字体", font)
		tc.check = func(t *testing.T, m ribbonSemanticModel) { semanticEqual(t, "font", style(m, 1, 1).Font.Name, font) }
		cases = append(cases, tc)
	}
	for _, size := range []int{8, 9, 10, 11, 12, 14, 16, 18, 20, 24, 28, 36} {
		tc := semanticCase("home", "字号", strconv.Itoa(size))
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			semanticEqual(t, "font size", style(m, 1, 1).Font.Size, float64(size))
		}
		cases = append(cases, tc)
	}
	for _, tab := range []string{"home", "data"} {
		for _, item := range []struct {
			label string
			order [3]string
		}{
			{"升序", [3]string{"Apple 中文", "Apple 中文", "Pear"}},
			{"降序", [3]string{"Pear", "Apple 中文", "Apple 中文"}},
		} {
			tc := semanticCase(tab, "排序", item.label)
			tc.check = func(t *testing.T, m ribbonSemanticModel) {
				ws := m.book.ActiveSheet()
				semanticEqual(t, "header", ws.Cell(0, 0).Value.Str, "Product")
				for i, want := range item.order {
					semanticEqual(t, "sorted product", ws.Cell(i+1, 0).Value.Str, want)
				}
			}
			cases = append(cases, tc)
		}
	}
	for _, tab := range []string{"home", "view"} {
		for _, item := range []struct {
			label      string
			rows, cols int
		}{
			{"冻结窗格", 2, 1}, {"冻结行", 2, 0}, {"冻结列", 0, 1}, {"冻结表头", 1, 0}, {"冻结首行", 1, 0}, {"冻结首列", 0, 1},
		} {
			tc := semanticCase(tab, "冻结窗格", item.label)
			tc.check = func(t *testing.T, m ribbonSemanticModel) {
				rows, cols := m.book.ActiveSheet().Freeze()
				semanticEqual(t, "frozen rows", rows, item.rows)
				semanticEqual(t, "frozen columns", cols, item.cols)
			}
			cases = append(cases, tc)
		}
	}
	for _, scale := range []int{50, 75, 100, 125, 150, 200} {
		tc := semanticCase("page", "打印缩放", fmt.Sprintf("%d%%", scale))
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			p := m.book.ActiveSheet().PrintSettings()
			semanticEqual(t, "print scale", p.Scale, scale)
			semanticEqual(t, "fit", p.Fit, false)
		}
		cases = append(cases, tc)
	}
	for _, item := range []struct {
		label string
		paper int
	}{
		{"A4（21 × 29.7 厘米）", 9}, {"A3（29.7 × 42 厘米）", 8}, {"B5（17.6 × 25 厘米）", 13}, {"Letter（8.5 × 11 英寸）", 1},
	} {
		tc := semanticCase("page", "纸张大小", item.label)
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			semanticEqual(t, "paper size", m.book.ActiveSheet().PrintSettings().PaperSize, item.paper)
		}
		cases = append(cases, tc)
	}
	for _, label := range []string{"纵向", "横向"} {
		tc := semanticCase("page", "纸张方向", label)
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			semanticEqual(t, "landscape", m.book.ActiveSheet().PrintSettings().Landscape, label == "横向")
		}
		cases = append(cases, tc)
	}
	for _, symbol := range []string{"©", "®", "™", "°", "×", "÷", "±", "≤", "≥", "√", "∞", "π", "¥", "€", "→", "★"} {
		tc := semanticCase("insert", "符号", symbol)
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			semanticEqual(t, "symbol", m.book.ActiveSheet().Cell(0, 0).Value.Str, "Product"+symbol)
		}
		cases = append(cases, tc)
	}
	return cases
}
