package shell

import (
	"bytes"
	"math"
	"testing"
	"time"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/xuri/excelize/v2"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
)

func xlsSemanticToolsCases() []ribbonSemanticCase {
	manager := semanticCase("home", "条件格式", "管理规则…")
	manager.setup = func(t *testing.T, s *Shell) {
		rule := sheet.CondRule{
			Kind: sheet.CondGreater, First: sheet.Value{Kind: sheet.Number, Num: 3},
			Style: sheet.StylePatch{Fill: xlsPtr("123456")},
		}
		xlsSemanticSelect(t, s, "B2:B4",
			sheet.AddCondFmt{Sheet: "Sheet1", Rng: xlsRange(1, 1, 3, 1), Rule: rule})
	}
	manager.fill = func(t *testing.T, d *ui.Driver) {
		if _, ok := d.FindText("B2:B4"); !ok {
			t.Fatal("rule range is absent from the manager")
		}
	}
	manager.submit = func(t *testing.T, d *ui.Driver, apply bool) {
		if apply {
			semanticDialogButton(t, d, i18n.T("ribbon.toolbar.delete"))
		}
		semanticDialogButton(t, d, i18n.T("shell.commands.close"))
	}
	manager.check = func(t *testing.T, m ribbonSemanticModel) {
		semanticEqual(t, "removed conditional rule", len(m.book.Sheet("Sheet1").ConditionalRanges()), 0)
	}

	symbol := semanticCase("insert", "符号", "更多符号…")
	symbol.setup = func(t *testing.T, s *Shell) { xlsSemanticSelect(t, s, "E5") }
	symbol.fill = func(t *testing.T, d *ui.Driver) { click(t, d, a11y.RoleButton, "∑") }
	symbol.check = func(t *testing.T, m ribbonSemanticModel) {
		semanticEqual(t, "inserted symbol", m.book.Sheet("Sheet1").Cell(4, 4).Value.Str, "∑")
	}

	print := semanticCase("page", "打印预览")
	var pdf []byte
	var copies int
	print.setup = func(_ *testing.T, s *Shell) {
		pdf, copies = nil, 0
		s.pdf.print = func(data []byte, n int) error { pdf, copies = data, n; return nil }
	}
	print.fill = func(t *testing.T, d *ui.Driver) {
		semanticType(t, d, i18n.T("pdf.print.copies"), "3")
		click(t, d, a11y.RoleCombobox, i18n.T("word.view.orientation"))
		click(t, d, a11y.RoleOption, i18n.T("word.view.landscape"))
	}
	print.confirm = i18n.T("shell.commands.print")
	print.checkUI = func(t *testing.T, _ *Shell, _ *ui.Driver) {
		pages, err := api.PageDims(t.Context(), bytes.NewReader(pdf), nil)
		if err != nil {
			t.Fatal(err)
		}
		semanticEqual(t, "requested copies", copies, 3)
		if len(pages) != 1 || pages[0].Width <= pages[0].Height {
			t.Fatalf("landscape print pages = %v", pages)
		}
	}
	print.checkCancel = func(t *testing.T, s *Shell) {
		semanticEqual(t, "preview closed", s.activeXLS().printView.open, false)
		semanticEqual(t, "zero copies submitted", copies, 0)
	}

	diagnostics := semanticCase("formulas", "计算选项", "公式计算诊断")
	diagnostics.setup = func(t *testing.T, s *Shell) {
		xlsSemanticSelect(t, s, "A1", sheet.SetCells{Sheet: "Sheet1", At: sheet.Ref{Row: 1, Col: 4}, Cells: [][]sheet.Cell{{{Formula: "E2"}}}})
	}
	diagnostics.fill = func(t *testing.T, d *ui.Driver) {
		label := i18n.T("sheet.dropdown.formulaCount", "count", "2")
		if _, ok := d.FindText(label); !ok {
			t.Fatalf("formula count output %q missing", label)
		}
	}
	diagnostics.submit = func(t *testing.T, d *ui.Driver, apply bool) {
		if apply {
			click(t, d, a11y.RoleButton, "Sheet1!E2")
		} else {
			semanticDialogButton(t, d, i18n.T("shell.commands.close"))
		}
	}
	diagnostics.checkUI = func(t *testing.T, s *Shell, _ *ui.Driver) {
		_, v := s.activeXLS().current()
		semanticEqual(t, "navigated to circular formula", v.Active(), sheet.Ref{Row: 1, Col: 4})
	}
	diagnostics.checkCancel = func(t *testing.T, s *Shell) {
		_, v := s.activeXLS().current()
		semanticEqual(t, "selection after closing without navigation", v.Active(), sheet.Ref{})
	}

	spelling := semanticCase("review", "拼写检查", "拼写检查")
	spelling.setup = func(t *testing.T, s *Shell) {
		xlsSemanticSelect(t, s, "A1", sheet.SetCells{Sheet: "Sheet1", At: sheet.Ref{Row: 4, Col: 4},
			Cells: [][]sheet.Cell{{{Value: sheet.Value{Kind: sheet.String, Str: "mispeling"}}}}})
	}
	spelling.fill = func(t *testing.T, d *ui.Driver) {
		if _, ok := d.FindText("Sheet1 · E5  mispeling"); !ok {
			t.Fatal("spelling report missing E5")
		}
	}
	spelling.confirm, spelling.cancel = i18n.T("shell.commands.close"), i18n.T("shell.commands.close")
	spelling.checkUI = func(t *testing.T, s *Shell, _ *ui.Driver) {
		semanticEqual(t, "spelling dialog closed", s.proofing.open, false)
	}

	language := semanticCase("review", "拼写检查", "设置校对语言…")
	language.fill = func(t *testing.T, d *ui.Driver) {
		click(t, d, a11y.RoleCheckbox, i18n.T("sheet.dropdown.skipProofing"))
	}
	language.checkUI = func(t *testing.T, s *Shell, _ *ui.Driver) {
		semanticEqual(t, "spelling suppression enabled", s.activeXLS().review.skipProofing, true)
	}
	language.checkCancel = func(t *testing.T, s *Shell) {
		semanticEqual(t, "spelling suppression after cancel", s.activeXLS().review.skipProofing, false)
	}

	speech := semanticCase("review", "朗读", "显示朗读工具栏")
	speech.checkUI = func(t *testing.T, s *Shell, _ *ui.Driver) {
		semanticEqual(t, "speech toolbar shown", s.activeXLS().review.toolbar, true)
	}

	breaks := semanticCase("view", "分页预览")
	breaks.checkUI = func(t *testing.T, s *Shell, _ *ui.Driver) {
		x := s.activeXLS()
		_, v := x.current()
		semanticEqual(t, "displayed page boundaries in worksheet", v.pageBreakPreview && len(v.breakPages) > 0, true)
		semanticEqual(t, "print dialog", x.printView.open, false)
	}

	reading := semanticCase("view", "阅读模式", "更多颜色…")
	reading.fill = func(t *testing.T, d *ui.Driver) {
		semanticType(t, d, i18n.T("sheet.dropdown.readingColorHex"), "#397DA1")
	}
	reading.checkUI = func(t *testing.T, s *Shell, _ *ui.Driver) {
		_, v := s.activeXLS().current()
		semanticEqual(t, "reading mode enabled", v.reading, true)
		semanticEqual(t, "custom reading tint", v.readingTint, "397DA1")
	}
	reading.checkCancel = func(t *testing.T, s *Shell) {
		_, v := s.activeXLS().current()
		semanticEqual(t, "reading mode after cancel", v.reading, false)
		semanticEqual(t, "reading tint after cancel", v.readingTint, "")
	}

	cases := []ribbonSemanticCase{manager, symbol, print, diagnostics, spelling, language, speech, breaks, reading}
	for _, name := range []string{"TODAY", "NOW"} {
		tc := xlsSemanticFormulaCase(semanticCase("formulas", "日期时间", name), name, ribbonFormulaExample{}, false)
		var start time.Time
		tc.setup = func(t *testing.T, s *Shell) {
			xlsSemanticSelect(t, s, "E2")
			start = time.Now()
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			cell := m.book.Sheet("Sheet1").Cell(1, 4)
			semanticEqual(t, "formula", cell.Formula, name+"()")
			semanticEqual(t, "serial kind", cell.Value.Kind, sheet.Number)
			serial := func(v time.Time) float64 {
				_, zone := v.Zone()
				n := 25569 + float64(v.Unix()+int64(zone))/86400
				if name == "TODAY" {
					n = math.Floor(n)
				}
				return n
			}
			if low, high := serial(start.Add(-time.Second)), serial(time.Now().Add(time.Second)); cell.Value.Num < low || cell.Value.Num > high {
				t.Errorf("%s serial %v outside [%v, %v]", name, cell.Value.Num, low, high)
			}
			if _, err := excelize.ExcelDateToTime(cell.Value.Num, false); err != nil {
				t.Fatal(err)
			}
		}
		cases = append(cases, tc)
	}
	return cases
}
