package shell

import (
	"testing"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
)

func xlsSemanticWorkflowCases() []ribbonSemanticCase {
	var cases []ribbonSemanticCase
	number := func(n float64) sheet.Cell { return sheet.Cell{Value: sheet.Value{Kind: sheet.Number, Num: n}} }
	literal := func(v string) sheet.Cell { return sheet.Cell{Value: sheet.Value{Kind: sheet.String, Str: v}} }
	for _, tab := range []string{"insert", "data"} {
		pivot := semanticCase(tab, "数据透视表")
		pivot.fill = func(t *testing.T, d *ui.Driver) {
			semanticType(t, d, i18n.T("sheet.advanced.dataRange"), "A1:C3")
			click(t, d, a11y.RoleCombobox, i18n.T("sheet.advanced.values"))
			click(t, d, a11y.RoleOption, "Price")
		}
		pivot.check = func(t *testing.T, m ribbonSemanticModel) {
			ws := m.book.Sheet("数据透视表")
			if ws == nil {
				t.Fatal("pivot output sheet missing")
			}
			semanticEqual(t, "pivot row label", ws.Cell(1, 0).Value.Str, "Apple 中文")
			semanticEqual(t, "pivot first sum", ws.Cell(1, 1).Value.Num, 9.0)
			semanticEqual(t, "pivot total", ws.Cell(3, 1).Value.Num, 14.0)
			semanticEqual(t, "persisted native pivot", m.book.HasPivotName("数据透视表1"), true)
		}
		cases = append(cases, pivot)
	}
	slicer := semanticCase("insert", "切片器")
	slicer.setup = func(t *testing.T, s *Shell) {
		xlsSemanticSelect(t, s, "A1:C4", sheet.InsertTable{Sheet: "Sheet1", Range: xlsRange(0, 0, 3, 2)})
	}
	slicer.fill = func(t *testing.T, d *ui.Driver) {
		click(t, d, a11y.RoleCombobox, i18n.T("sheet.m6.field"))
		click(t, d, a11y.RoleOption, "Price")
		semanticType(t, d, i18n.T("sheet.advanced.startingCell"), "E5")
	}
	slicer.check = func(t *testing.T, m ribbonSemanticModel) {
		values := m.book.Slicers("Sheet1")
		if len(values) != 1 {
			t.Fatalf("slicers = %+v", values)
		}
		semanticEqual(t, "field", values[0].Field, "Price")
		semanticEqual(t, "anchor", values[0].At, sheet.Ref{Row: 4, Col: 4})
	}
	cases = append(cases, slicer)
	for i, name := range []string{"标记重复数据", "标记唯一数据", "提取重复数据", "提取唯一数据"} {
		duplicates, extract := i%2 == 0, i >= 2
		tc := semanticCase("data", "数据对比", name)
		tc.setup = func(t *testing.T, s *Shell) {
			xlsSemanticSelect(t, s, "A2:B4", sheet.AddSheet{Name: "Reference"},
				sheet.SetCells{Sheet: "Reference", Cells: [][]sheet.Cell{{literal("Pear")}}})
		}
		tc.fill = func(t *testing.T, d *ui.Driver) {
			semanticType(t, d, i18n.T("sheet.parity.source"), "A2:B4")
			semanticType(t, d, i18n.T("sheet.parity.reference"), "Reference!A1")
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			if extract {
				ws := m.book.Sheet("数据对比")
				if ws == nil {
					t.Fatal("comparison output sheet missing")
				}
				if duplicates {
					semanticEqual(t, "duplicate row key", ws.Cell(0, 0).Value.Str, "Pear")
					semanticEqual(t, "duplicate row value", ws.Cell(0, 1).Value.Num, 5.0)
					semanticEqual(t, "end of output", ws.Cell(1, 0).Value.Kind, sheet.Empty)
				} else {
					for row := range 2 {
						semanticEqual(t, "unique row key", ws.Cell(row, 0).Value.Str, "Apple 中文")
						semanticEqual(t, "unique row value", ws.Cell(row, 1).Value.Num, 9.0)
					}
					semanticEqual(t, "end of output", ws.Cell(2, 0).Value.Kind, sheet.Empty)
				}
				return
			}
			ws := m.book.Sheet("Sheet1")
			want := [3]string{"", "FFC7CE", ""}
			if !duplicates {
				want = [3]string{"FFF2CC", "", "FFF2CC"}
			}
			for i, color := range want {
				semanticEqual(t, "key fill", m.book.Style(ws.Cell(i+1, 0).StyleID).Fill, color)
				semanticEqual(t, "value fill", m.book.Style(ws.Cell(i+1, 1).StyleID).Fill, "")
			}
		}
		cases = append(cases, tc)
	}
	record := semanticCase("data", "查找录入")
	record.setup = func(t *testing.T, s *Shell) { xlsSemanticSelect(t, s, "A2") }
	record.fill = func(t *testing.T, d *ui.Driver) {
		semanticType(t, d, "查找值", "Pear")
		click(t, d, a11y.RoleButton, "下一条")
		semanticType(t, d, "Price", "23")
	}
	record.check = func(t *testing.T, m ribbonSemanticModel) {
		ws := m.book.Sheet("Sheet1")
		semanticEqual(t, "Pear price", ws.Cell(2, 1).Value.Num, 23.0)
		semanticEqual(t, "Apple price", ws.Cell(1, 1).Value.Num, 9.0)
	}
	cases = append(cases, record)
	consolidate := semanticCase("data", "合并计算")
	consolidate.setup = func(t *testing.T, s *Shell) {
		xlsSemanticSelect(t, s, "A1:C4", sheet.AddSheet{Name: "Reference"},
			sheet.SetCells{Sheet: "Reference", Cells: [][]sheet.Cell{{number(4), number(8)}}})
	}
	consolidate.fill = func(t *testing.T, d *ui.Driver) {
		semanticType(t, d, i18n.T("sheet.advanced.startingCell"), "E8")
		for _, value := range []string{"B2:C3", "Reference!A1:B1"} {
			semanticType(t, d, "引用区域", value)
			click(t, d, a11y.RoleButton, "添加")
		}
	}
	consolidate.check = func(t *testing.T, m ribbonSemanticModel) {
		ws := m.book.Sheet("Sheet1")
		semanticEqual(t, "first merged row", [2]float64{ws.Cell(7, 4).Value.Num, ws.Cell(7, 5).Value.Num}, [2]float64{13, 11})
		semanticEqual(t, "second merged row", [2]float64{ws.Cell(8, 4).Value.Num, ws.Cell(8, 5).Value.Num}, [2]float64{5, 2})
	}
	cases = append(cases, consolidate)
	for _, tab := range []string{"data", "tools"} {
		goal := semanticCase(tab, "模拟分析", "单变量求解")
		goal.setup = func(t *testing.T, s *Shell) {
			xlsSemanticSelect(t, s, "F2", sheet.SetCells{Sheet: "Sheet1", At: sheet.Ref{Row: 1, Col: 4},
				Cells: [][]sheet.Cell{{number(2), {Formula: "E2^2"}}}})
		}
		goal.fill = func(t *testing.T, d *ui.Driver) {
			semanticType(t, d, i18n.T("sheet.m6.goalValue"), "81")
			semanticType(t, d, i18n.T("sheet.m6.changingCell"), "E2")
		}
		goal.check = func(t *testing.T, m ribbonSemanticModel) {
			ws := m.book.Sheet("Sheet1")
			semanticNear(t, "solved input", ws.Cell(1, 4).Value.Num, 9)
			semanticNear(t, "target output", ws.Cell(1, 5).Value.Num, 81)
		}
		cases = append(cases, goal)
		solver := semanticCase(tab, "模拟分析", "规划求解")
		solver.setup = func(t *testing.T, s *Shell) {
			xlsSemanticSelect(t, s, "G2", sheet.SetCells{Sheet: "Sheet1", At: sheet.Ref{Row: 1, Col: 4},
				Cells: [][]sheet.Cell{{number(0), number(0), {Formula: "3*E2+2*F2"}, {Formula: "E2+F2"}, {Formula: "E2"}}}})
		}
		solver.fill = func(t *testing.T, d *ui.Driver) {
			semanticType(t, d, i18n.T("sheet.m6.variableRange"), "E2:F2")
			for i, pair := range [][2]string{{"H2", "4"}, {"I2", "2"}} {
				click(t, d, a11y.RoleButton, i18n.T("sheet.m6.addConstraint"))
				semanticTypeOccurrence(t, d, i18n.T("sheet.m6.constraintCell"), pair[0], i)
				semanticTypeOccurrence(t, d, i18n.T("sheet.m6.constraintLimit"), pair[1], i)
			}
		}
		solver.check = func(t *testing.T, m ribbonSemanticModel) {
			ws := m.book.Sheet("Sheet1")
			semanticNear(t, "first variable", ws.Cell(1, 4).Value.Num, 2)
			semanticNear(t, "second variable", ws.Cell(1, 5).Value.Num, 2)
			semanticNear(t, "maximum", ws.Cell(1, 6).Value.Num, 10)
		}
		cases = append(cases, solver)
		table := semanticCase(tab, "模拟分析", "模拟运算表")
		table.setup = func(t *testing.T, s *Shell) {
			xlsSemanticSelect(t, s, "E4:G6",
				sheet.SetCells{Sheet: "Sheet1", At: sheet.Ref{Row: 1, Col: 4},
					Cells: [][]sheet.Cell{{number(2), number(3), {Formula: "E2*F2"}}}},
				sheet.SetCells{Sheet: "Sheet1", At: sheet.Ref{Row: 3, Col: 4},
					Cells: [][]sheet.Cell{{{Formula: "G2"}, number(7), number(11)}, {number(3)}, {number(5)}}})
		}
		table.fill = func(t *testing.T, d *ui.Driver) {
			semanticType(t, d, i18n.T("sheet.m6.rowInput"), "E2")
			semanticType(t, d, i18n.T("sheet.m6.columnInput"), "F2")
		}
		table.check = func(t *testing.T, m ribbonSemanticModel) {
			ws := m.book.Sheet("Sheet1")
			for i, row := range [2][2]float64{{21, 33}, {35, 55}} {
				semanticEqual(t, "computed result row", [2]float64{ws.Cell(4+i, 5).Value.Num, ws.Cell(4+i, 6).Value.Num}, row)
			}
			semanticEqual(t, "source formula result", ws.Cell(1, 6).Value.Num, 6.0)
		}
		cases = append(cases, table)
	}
	return cases
}

func semanticTypeOccurrence(t *testing.T, d *ui.Driver, label, value string, index int) {
	t.Helper()
	nodes := d.A11yFindAll(a11y.RoleTextbox, label)
	if index >= len(nodes) {
		t.Fatalf("textbox %q occurrence %d unavailable", label, index+1)
	}
	d.Click(center(nodes[index].Bounds))
	d.Type(value)
	d.Settle()
}
