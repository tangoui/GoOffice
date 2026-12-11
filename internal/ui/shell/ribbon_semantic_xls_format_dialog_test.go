package shell

import (
	"testing"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
)

func xlsSemanticFormatDialogCases() []ribbonSemanticCase {
	var cases []ribbonSemanticCase
	for _, tc := range []ribbonSemanticCase{
		semanticCase("home", "设置单元格格式"),
		semanticCase("home", "设置单元格格式"),
		semanticCase("home", "设置单元格格式"),
		semanticCase("home", "设置", "设置单元格格式…"),
		semanticCase("home", "文字方向", "设置单元格格式…"),
		semanticCase("home", "合并居中", "设置单元格格式…"),
		semanticCase("home", "单元格", "设置单元格格式…"),
		semanticCase("home", "边框选项", "其他边框…"),
	} {
		if tc.button == "设置单元格格式" {
			for _, old := range cases {
				if old.button == tc.button {
					tc.occurrence++
				}
			}
		}
		tc.setup = func(t *testing.T, s *Shell) { xlsSemanticSelect(t, s, "B2") }
		tc.fill = func(t *testing.T, d *ui.Driver) {
			click(t, d, a11y.RoleTab, i18n.T("sheet.format.pattern"))
			semanticType(t, d, i18n.T("ribbon.toolbar.fillColor"), "47A37F")
			click(t, d, a11y.RoleTab, i18n.T("ribbon.toolbar.align"))
			click(t, d, a11y.RoleCombobox, i18n.T("sheet.format.horizontalAlignment"))
			click(t, d, a11y.RoleOption, i18n.T("ribbon.toolbar.alignRight"))
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			cell := m.book.ActiveSheet().Cell(1, 1)
			style := m.book.Style(cell.StyleID)
			semanticEqual(t, "selected fill", style.Fill, "47A37F")
			semanticEqual(t, "selected alignment", style.HAlign, "right")
			semanticEqual(t, "cell value retained", cell.Value.Num, 9.0)
		}
		cases = append(cases, tc)
	}
	for _, entry := range []struct {
		button, leaf string
		inserts      bool
	}{
		{"单元格", "插入单元格…", true}, {"单元格", "删除单元格…", false},
		{"行和列", "插入单元格…", true}, {"行和列", "删除单元格…", false},
	} {
		tc := semanticCase("home", entry.button, entry.leaf)
		if entry.button == "行和列" {
			tc.path = append(tc.path, entry.leaf)
		}
		tc.setup = func(t *testing.T, s *Shell) { xlsSemanticSelect(t, s, "B2") }
		tc.fill = func(t *testing.T, d *ui.Driver) { click(t, d, a11y.RoleRadio, i18n.T("sheet.structure.entireRow")) }
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			ws := m.book.ActiveSheet()
			count, _ := ws.Bounds()
			if entry.inserts {
				semanticEqual(t, "row count", count, 5)
				semanticEqual(t, "new row", ws.Cell(1, 0).Value.Kind, sheet.Empty)
				semanticEqual(t, "prior row moved down", ws.Cell(2, 0).Value.Str, "Apple 中文")
			} else {
				semanticEqual(t, "row count", count, 3)
				semanticEqual(t, "next row moved up", ws.Cell(1, 0).Value.Str, "Pear")
			}
		}
		cases = append(cases, tc)
	}
	return cases
}
