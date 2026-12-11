package shell

import (
	"slices"
	"testing"

	"github.com/tangoui/tango/ui"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
)

func xlsSemanticOutputCases() []ribbonSemanticCase {
	var cases []ribbonSemanticCase
	for _, entry := range []struct {
		label   string
		margins sheet.PrintMargins
	}{
		{"普通", sheet.PrintMargins{Left: .7, Right: .7, Top: .75, Bottom: .75}},
		{"窄", sheet.PrintMargins{Left: .25, Right: .25, Top: .5, Bottom: .5}},
		{"宽", sheet.PrintMargins{Left: 1, Right: 1, Top: 1, Bottom: 1}},
	} {
		tc := semanticCase("page", "页边距", entry.label)
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			semanticEqual(t, "print margins", m.book.ActiveSheet().PrintSettings().Margins, entry.margins)
		}
		cases = append(cases, tc)
	}
	for _, entry := range []struct {
		label         string
		fit           bool
		width, height int
	}{
		{"无缩放", false, 0, 0}, {"将工作表调整为一页", true, 1, 1}, {"将所有列调整为一页", true, 1, 0}, {"将所有行调整为一页", true, 0, 1},
	} {
		tc := semanticCase("page", "打印缩放", entry.label)
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			p := m.book.ActiveSheet().PrintSettings()
			semanticEqual(t, "fit enabled", p.Fit, entry.fit)
			semanticEqual(t, "fit width", p.FitWidth, entry.width)
			semanticEqual(t, "fit height", p.FitHeight, entry.height)
		}
		cases = append(cases, tc)
	}
	for _, label := range []string{"设置打印区域", "取消打印区域", "添加打印区域"} {
		tc := semanticCase("page", "打印区域", label)
		tc.setup = func(t *testing.T, s *Shell) {
			var ops []sheet.Op
			if label == "添加打印区域" {
				initial := xlsRange(0, 0, 0, 0)
				ops = append(ops, sheet.SetPrintArea{Sheet: "Sheet1", Range: &initial})
			}
			xlsSemanticSelect(t, s, "B2:C3", ops...)
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			var ranges []string
			for _, area := range m.book.ActiveSheet().PrintSettings().Areas {
				top, left, bottom, right := area.Limits()
				ranges = append(ranges, sheet.FormatRef(sheet.Ref{Row: top, Col: left})+":"+sheet.FormatRef(sheet.Ref{Row: bottom, Col: right}))
			}
			want := []string{"B2:C3"}
			if label == "添加打印区域" {
				want = []string{"A1:A1", "B2:C3"}
			}
			if label == "取消打印区域" {
				want = nil
			}
			semanticEqual(t, "print areas", slices.Equal(ranges, want), true)
		}
		cases = append(cases, tc)
	}
	for _, tc := range []ribbonSemanticCase{
		semanticCase("page", "分页", "插入分页符"), semanticCase("page", "插入分页符"),
		semanticCase("page", "分页", "删除分页符"), semanticCase("page", "分页", "重置所有分页符"),
	} {
		insert := len(tc.path) == 0 || tc.path[0] == "插入分页符"
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			p := m.book.ActiveSheet().PrintSettings()
			if insert {
				semanticEqual(t, "row break", slices.Equal(p.RowBreaks, []int{2}), true)
				semanticEqual(t, "column break", slices.Equal(p.ColumnBreaks, []int{1}), true)
			} else {
				semanticEqual(t, "row breaks", len(p.RowBreaks), 0)
				semanticEqual(t, "column breaks", len(p.ColumnBreaks), 0)
			}
		}
		cases = append(cases, tc)
	}
	for _, label := range []string{"打印网格线", "打印行列标题"} {
		tc := semanticCase("page", label)
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			p := m.book.ActiveSheet().PrintSettings()
			semanticEqual(t, "print grid", p.Grid, label == "打印网格线")
			semanticEqual(t, "print headings", p.Headings, label == "打印行列标题")
		}
		cases = append(cases, tc)
	}
	titles := semanticCase("page", "打印标题")
	titles.confirm = i18n.T("pdf.redact.apply")
	titles.fill = func(t *testing.T, d *ui.Driver) {
		semanticType(t, d, i18n.T("sheet.print.repeatRows"), "2:4")
		semanticType(t, d, i18n.T("sheet.print.repeatColumns"), "B:C")
	}
	titles.check = func(t *testing.T, m ribbonSemanticModel) {
		p := m.book.ActiveSheet().PrintSettings()
		semanticEqual(t, "repeated rows", p.TitleRows, sheet.PrintTracks{First: 2, Last: 4})
		semanticEqual(t, "repeated columns", p.TitleColumns, sheet.PrintTracks{First: 2, Last: 3})
	}
	cases = append(cases, titles)
	hf := semanticCase("page", "页眉页脚")
	hf.confirm = i18n.T("pdf.redact.apply")
	hf.fill = func(t *testing.T, d *ui.Driver) {
		semanticType(t, d, i18n.T("sheet.print.header"), "Audit report")
		semanticType(t, d, i18n.T("sheet.print.footer"), "&CPage &P")
	}
	hf.check = func(t *testing.T, m ribbonSemanticModel) {
		p := m.book.ActiveSheet().PrintSettings()
		semanticEqual(t, "header", p.Header, "&CAudit report")
		semanticEqual(t, "footer", p.Footer, "&CPage &P")
	}
	cases = append(cases, hf)

	for _, tab := range []string{"insert", "page"} {
		tc := semanticCase(tab, "水印", "插入水印…")
		tc.fill = func(t *testing.T, d *ui.Driver) { semanticType(t, d, i18n.T("ribbon.toolbar.text"), "Audit watermark") }
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			ws := m.book.ActiveSheet()
			semanticEqual(t, "watermark marker", m.book.SheetHasWatermark(ws.Name()), true)
			img := ws.Background()
			if img == nil {
				t.Fatal("watermark bitmap missing")
			}
			w, h := img.Bounds().Dx(), img.Bounds().Dy()
			semanticEqual(t, "bitmap dimensions", [2]int{w, h}, [2]int{350, 205})
			painted := 0
			for y := range h {
				for x := range w {
					_, _, _, a := img.At(x, y).RGBA()
					if a > 0 {
						painted++
					}
				}
			}
			if painted < 100 {
				t.Fatalf("watermark lacks visible pixels (%d)", painted)
			}
		}
		cases = append(cases, tc)
	}

	for _, tab := range []string{"home", "data"} {
		for _, entry := range []struct {
			label, address string
			position       [2]int
			value          float64
		}{
			{"向下填充", "B2:B3", [2]int{2, 1}, 9}, {"向上填充", "B2:B3", [2]int{1, 1}, 5},
			{"向右填充", "B2:C2", [2]int{1, 2}, 9}, {"向左填充", "B2:C2", [2]int{1, 1}, 3},
		} {
			tc := semanticCase(tab, "填充", entry.label)
			tc.setup = func(t *testing.T, s *Shell) { xlsSemanticSelect(t, s, entry.address) }
			tc.check = func(t *testing.T, m ribbonSemanticModel) {
				value := m.book.ActiveSheet().Cell(entry.position[0], entry.position[1]).Value
				semanticEqual(t, "copied value", value, sheet.Value{Kind: sheet.Number, Num: entry.value})
			}
			cases = append(cases, tc)
		}
	}
	for _, label := range []string{"隐藏行", "隐藏列", "取消隐藏行", "取消隐藏列"} {
		row := label == "隐藏行" || label == "取消隐藏行"
		hidden := label == "隐藏行" || label == "隐藏列"
		tc := semanticCase("home", "行和列", "隐藏与取消隐藏", label)
		tc.setup = func(t *testing.T, s *Shell) {
			var ops []sheet.Op
			if !hidden {
				ops = append(ops, sheet.SetHidden{Sheet: "Sheet1", IsRow: row, Index: 1, Hidden: true})
			}
			address := "B2"
			if !hidden {
				address = "A1:C3"
			}
			xlsSemanticSelect(t, s, address, ops...)
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			s := m.book.ActiveSheet()
			semanticEqual(t, "selected axis", s.Hidden(row, 1), hidden)
			semanticEqual(t, "adjacent axis", s.Hidden(row, 2), false)
		}
		cases = append(cases, tc)
	}
	for _, entry := range []struct{ label, mode string }{{"自动", "auto"}, {"手动", "manual"}, {"自动计算（模拟运算表除外）", "autoNoTable"}} {
		tc := semanticCase("formulas", "计算选项", entry.label)
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			semanticEqual(t, "calculation mode", m.book.CalculationMode(), entry.mode)
		}
		cases = append(cases, tc)
	}
	return cases
}
