package shell

import (
	"strings"
	"testing"

	"onepage-office/internal/core/sheet"
)

func xlsSemanticRemainingCases() []ribbonSemanticCase {
	var cases []ribbonSemanticCase
	for _, label := range []string{"边框", "填充颜色", "字体颜色"} {
		tc := semanticCase("home", label)
		tc.setup = func(t *testing.T, s *Shell) {
			xlsSemanticSelect(t, s, "B2:C3")
			x := s.activeXLS()
			x.colorInk, x.colorFill = "4734AB", "D33951"
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			ws := m.book.ActiveSheet()
			for _, at := range []sheet.Ref{{Row: 1, Col: 1}, {Row: 2, Col: 2}} {
				st := m.book.Style(ws.Cell(at.Row, at.Col).StyleID)
				switch label {
				case "边框":
					for _, side := range st.Border {
						semanticEqual(t, "all edges drawn", side.Style, 1)
					}
				case "填充颜色":
					semanticEqual(t, "remembered fill", st.Fill, "D33951")
				case "字体颜色":
					semanticEqual(t, "remembered ink", st.Font.Color, "4734AB")
				}
			}
		}
		cases = append(cases, tc)
	}
	for _, label := range []string{"最适合的行高", "最适合的列宽"} {
		row := label == "最适合的行高"
		tc := semanticCase("home", "行和列", label)
		tc.setup = func(t *testing.T, s *Shell) {
			example := sheet.Cell{Value: sheet.Value{Kind: sheet.String, Str: strings.Repeat("Wide ", 12)}}
			xlsSemanticSelect(t, s, "B2", sheet.SetCells{Sheet: "Sheet1", At: sheet.Ref{Row: 1, Col: 1}, Cells: [][]sheet.Cell{{example}}},
				sheet.SetAxisSize{Sheet: "Sheet1", Row: row, First: 1, Last: 1, Size: 5},
				sheet.SetAxisSize{Sheet: "Sheet1", Row: row, First: 2, Last: 2, Size: 21})
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			ws := m.book.ActiveSheet()
			size, neighbor := ws.ColWidth(1), ws.ColWidth(2)
			if row {
				size, neighbor = ws.RowHeight(1), ws.RowHeight(2)
			}
			if !(size > 10) {
				t.Errorf("fit kept an undersized track: %.1f", size)
			}
			semanticEqual(t, "other track unchanged", neighbor, 21.0)
		}
		cases = append(cases, tc)
	}
	for _, label := range []string{"重新计算", "计算工作表"} {
		tc := semanticCase("formulas", label)
		tc.setup = func(t *testing.T, s *Shell) {
			xlsSemanticSelect(t, s, "C4", sheet.SetCalculationMode{Mode: "manual"},
				sheet.SetCells{Sheet: "Sheet1", At: sheet.Ref{Row: 1, Col: 2}, Cells: [][]sheet.Cell{{{Value: sheet.Value{Kind: sheet.Number, Num: 31}}}}})
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			c := m.book.ActiveSheet().Cell(3, 2)
			semanticEqual(t, "formula retained", c.Formula, "SUM(C2:C3)")
			semanticEqual(t, "updated cached sum", c.Value.Num, 33.0)
		}
		cases = append(cases, tc)
	}
	lock := semanticCase("review", "锁定单元格")
	lock.setup = func(t *testing.T, s *Shell) {
		xlsSemanticSelect(t, s, "B2", sheet.SetStyle{Sheet: "Sheet1", Rng: xlsRange(1, 1, 1, 1), Patch: sheet.StylePatch{Locked: xlsPtr(false)}})
	}
	lock.check = func(t *testing.T, m ribbonSemanticModel) {
		ws := m.book.ActiveSheet()
		semanticEqual(t, "cell lock", m.book.Style(ws.Cell(1, 1).StyleID).Locked, true)
	}
	cases = append(cases, lock)
	for _, entry := range []struct{ label, before, after string }{
		{"繁体中文", "审阅", "審閱"}, {"简体中文", "審閱", "审阅"},
	} {
		tc := semanticCase("review", "简繁转换", entry.label)
		tc.setup = func(t *testing.T, s *Shell) {
			xlsSemanticSelect(t, s, "A2", sheet.SetCells{Sheet: "Sheet1", At: sheet.Ref{Row: 1}, Cells: [][]sheet.Cell{{{Value: sheet.Value{Kind: sheet.String, Str: entry.before}}}}})
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			semanticEqual(t, "converted selected cell", m.book.ActiveSheet().Cell(1, 0).Value.Str, entry.after)
		}
		cases = append(cases, tc)
	}
	return cases
}
