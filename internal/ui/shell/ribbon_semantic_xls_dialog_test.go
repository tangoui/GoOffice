package shell

import (
	"slices"
	"testing"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
)

func xlsSemanticDataDialogs() []ribbonSemanticCase {
	var cases []ribbonSemanticCase
	for _, tab := range []string{"home", "data"} {
		for _, name := range []string{"填充数字序列", "序列…"} {
			tc := semanticCase(tab, "填充", name)
			tc.setup = func(t *testing.T, s *Shell) { xlsSemanticSelect(t, s, "B2:B4") }
			tc.fill = func(t *testing.T, d *ui.Driver) { semanticType(t, d, i18n.T("sheet.fill.stepValue"), "2.5") }
			tc.check = func(t *testing.T, m ribbonSemanticModel) {
				ws := m.book.ActiveSheet()
				for i, want := range []float64{9, 11.5, 14} {
					semanticEqual(t, "sequence row", ws.Cell(i+1, 1).Value, sheet.Value{Kind: sheet.Number, Num: want})
				}
			}
			cases = append(cases, tc)
		}
		blank := semanticCase(tab, "填充", "填充空白单元格")
		blank.setup = func(t *testing.T, s *Shell) { xlsSemanticSelect(t, s, "C4:C6") }
		blank.fill = func(t *testing.T, d *ui.Driver) { semanticType(t, d, i18n.T("sheet.advanced.values"), "42") }
		blank.check = func(t *testing.T, m ribbonSemanticModel) {
			ws := m.book.ActiveSheet()
			semanticEqual(t, "preserved formula", ws.Cell(3, 2).Formula, "SUM(C2:C3)")
			for r := 4; r <= 5; r++ {
				semanticEqual(t, "filled blank", ws.Cell(r, 2).Value, sheet.Value{Kind: sheet.Number, Num: 42})
			}
		}
		cases = append(cases, blank)
		for _, item := range []struct{ label, expected string }{
			{"在开头插入", "*Pear"}, {"在中间插入", "Pe*ar"}, {"在末尾插入", "Pear*"},
		} {
			tc := semanticCase(tab, "填充", "批量插入文本", item.label)
			tc.setup = func(t *testing.T, s *Shell) { xlsSemanticSelect(t, s, "A3") }
			tc.fill = func(t *testing.T, d *ui.Driver) {
				semanticType(t, d, i18n.T("ribbon.toolbar.text"), "*")
				if item.label == "在中间插入" {
					semanticType(t, d, i18n.T("sheet.dropdown.textPosition"), "2")
				}
			}
			tc.check = func(t *testing.T, m ribbonSemanticModel) {
				semanticEqual(t, "inserted text", m.book.ActiveSheet().Cell(2, 0).Value.Str, item.expected)
			}
			cases = append(cases, tc)
		}
		date := semanticCase(tab, "填充", "填充日期")
		date.setup = func(t *testing.T, s *Shell) { xlsSemanticSelect(t, s, "E2:E4") }
		date.fill = func(t *testing.T, d *ui.Driver) {
			semanticType(t, d, i18n.T("sheet.dropdown.startDate"), "2024-01-01")
			semanticType(t, d, i18n.T("sheet.fill.stepValue"), "3")
		}
		date.check = func(t *testing.T, m ribbonSemanticModel) {
			ws := m.book.ActiveSheet()
			for i, want := range []float64{45292, 45295, 45298} {
				cell := ws.Cell(i+1, 4)
				semanticEqual(t, "date serial", cell.Value, sheet.Value{Kind: sheet.Number, Num: want})
				semanticEqual(t, "date format", dateFormatForAudit(m.book.Style(cell.StyleID).NumFmt), true)
			}
		}
		cases = append(cases, date)
	}
	validity := semanticCase("data", "有效性", "有效性")
	validity.setup = func(t *testing.T, s *Shell) { xlsSemanticSelect(t, s, "E2:E4") }
	validity.fill = func(t *testing.T, d *ui.Driver) {
		click(t, d, a11y.RoleCombobox, i18n.T("sheet.advancedvalidation.allow"))
		click(t, d, a11y.RoleOption, i18n.T("sheet.advancedvalidation.list"))
		semanticType(t, d, i18n.T("sheet.advancedvalidation.listValues"), "red,green,blue")
	}
	validity.check = func(t *testing.T, m ribbonSemanticModel) {
		choices, err := m.book.ValidationChoices("Sheet1", sheet.Ref{Row: 2, Col: 4})
		if err != nil {
			t.Fatal(err)
		}
		semanticEqual(t, "validation choices", slices.Equal(choices, []string{"red", "green", "blue"}), true)
		err = m.book.ValidateInput("Sheet1", sheet.Ref{Row: 2, Col: 4}, sheet.Cell{Value: sheet.Value{Kind: sheet.String, Str: "purple"}})
		semanticEqual(t, "invalid choice rejected", err != nil, true)
	}
	cases = append(cases, validity)
	for _, tc := range []ribbonSemanticCase{semanticCase("home", "工作表", "保护工作表…"), semanticCase("review", "保护工作表")} {
		tc.fill = func(t *testing.T, d *ui.Driver) { semanticType(t, d, i18n.T("sheet.protect.password"), "audit-test") }
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			semanticEqual(t, "sheet protection", m.book.ActiveSheet().Protected(), true)
		}
		cases = append(cases, tc)
	}
	protect := semanticCase("review", "保护工作簿")
	protect.confirm = i18n.T("pdf.redact.apply")
	protect.fill = func(t *testing.T, d *ui.Driver) {
		semanticType(t, d, i18n.T("shell.protection.passwordToOpen"), "audit-test")
	}
	protect.check = func(t *testing.T, m ribbonSemanticModel) {
		semanticEqual(t, "workbook structure lock", m.book.StructureLocked(), true)
	}
	cases = append(cases, protect)
	table := semanticCase("insert", "表格")
	table.fill = func(t *testing.T, d *ui.Driver) { semanticType(t, d, i18n.T("sheet.advanced.dataRange"), "A1:B4") }
	table.check = func(t *testing.T, m ribbonSemanticModel) {
		targets := m.book.SlicerTargets()
		if len(targets) != 1 {
			t.Fatalf("inserted Excel Table = %+v", targets)
		}
		semanticEqual(t, "table fields", slices.Equal(targets[0].Fields, []string{"Product", "Price"}), true)
	}
	cases = append(cases, table)
	for _, entry := range []struct {
		label string
		kind  sheet.SparklineKind
	}{{"折线", sheet.SparklineLine}, {"柱形", sheet.SparklineColumn}, {"盈亏", sheet.SparklineWinLoss}} {
		tc := semanticCase("insert", "迷你图", entry.label)
		tc.fill = func(t *testing.T, d *ui.Driver) {
			semanticType(t, d, i18n.T("sheet.advanced.dataRange"), "B2:B4")
			semanticType(t, d, i18n.T("sheet.advanced.startingCell"), "E2")
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			values := m.book.ActiveSheet().Sparklines()
			if len(values) != 1 {
				t.Fatalf("sparklines = %+v", values)
			}
			value := values[0]
			semanticEqual(t, "sparkline target", sheet.FormatRef(value.At), "E2")
			semanticEqual(t, "source first cell", sheet.FormatRef(sheet.Ref{Row: value.Source.Start.Row, Col: value.Source.Start.Col}), "B2")
			semanticEqual(t, "source last cell", sheet.FormatRef(sheet.Ref{Row: value.Source.End.Row, Col: value.Source.End.Col}), "B4")
			semanticEqual(t, "chart type", value.Kind, entry.kind)
		}
		cases = append(cases, tc)
	}
	return cases
}

func dateFormatForAudit(format string) bool {
	return slices.Contains([]string{"yyyy-mm-dd", "yyyy/m/d", "mm-dd-yy"}, format)
}
