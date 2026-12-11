package shell

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/sheet"
)

func wordSemanticReportCases() []ribbonSemanticCase {
	var cases []ribbonSemanticCase
	for _, tc := range []ribbonSemanticCase{
		semanticCase("review", "比较", "比较"), semanticCase("tools", "效率工具", "校对服务", "比较文档"),
	} {
		tc.setup = func(t *testing.T, s *Shell) {
			d := docx.New()
			d.InsertParagraph(0, &docx.Paragraph{Inlines: []docx.Inline{&docx.Run{Text: "Revised source for audit"}}})
			path := filepath.Join(t.TempDir(), "comparison.docx")
			if err := d.Save(t.Context(), path); err != nil {
				t.Fatal(err)
			}
			s.opener = func(kind.Kind) ([]string, error) { return []string{path}, nil }
		}
		tc.fill = func(t *testing.T, d *ui.Driver) { semanticDialogButton(t, d, i18n.T("word.compare.browse")) }
		tc.confirm = i18n.T("ribbon.toolbar.compare")
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			semanticEqual(t, "revised text", strings.Contains(m.word.BodyText(), "Revised source for audit"), true)
			if len(m.word.Revisions()) == 0 {
				t.Fatal("comparison did not create revisions")
			}
		}
		cases = append(cases, tc)
	}
	proof := semanticCase("review", "拼写检查", "设置校对语言…")
	proof.fill = func(t *testing.T, d *ui.Driver) { click(t, d, a11y.RoleRadio, i18n.T("doc.dropdown.proofingJapanese")) }
	proof.check = func(t *testing.T, m ribbonSemanticModel) {
		semanticEqual(t, "stored proofing language", wordSemanticFirstRun(t, m).Language, "ja-JP")
	}
	cases = append(cases, proof)
	protection := semanticCase("review", "限制编辑")
	protection.fill = func(*testing.T, *ui.Driver) {}
	protection.confirm = i18n.T("word.restriction.startProtection")
	protection.check = func(t *testing.T, m ribbonSemanticModel) {
		semanticEqual(t, "document protection", m.word.Settings.ReadOnly, true)
	}
	cases = append(cases, protection)
	return cases
}

func xlsSemanticReportCases() []ribbonSemanticCase {
	var cases []ribbonSemanticCase
	evaluate := semanticCase("formulas", "公式求值")
	evaluate.fill = func(t *testing.T, d *ui.Driver) {
		click(t, d, a11y.RoleButton, i18n.T("sheet.parity.nextEvaluation"))
		click(t, d, a11y.RoleButton, i18n.T("sheet.parity.nextEvaluation"))
		if _, found := d.FindText("= 5"); !found {
			t.Fatal("formula dialog did not show calculated result")
		}
	}
	evaluate.confirm = i18n.T("shell.commands.close")
	evaluate.cancel = evaluate.confirm
	evaluate.checkUI = func(t *testing.T, s *Shell, _ *ui.Driver) {
		d := s.activeXLS().advanced.formulaTools
		semanticEqual(t, "evaluated formula", d.evaluation.Cell.Formula, "SUM(C2:C3)")
		semanticEqual(t, "calculated numeric result", d.evaluation.Cell.Value, sheet.Value{Kind: sheet.Number, Num: 5})
	}
	cases = append(cases, evaluate)
	for _, leaf := range []string{"错误检查", "循环引用"} {
		cycle := leaf == "循环引用"
		tc := semanticCase("formulas", "错误检查", leaf)
		tc.setup = func(t *testing.T, s *Shell) {
			formula := "1/0"
			if cycle {
				formula = "E2"
			}
			xlsSemanticSelect(t, s, "E2", sheet.SetCells{Sheet: "Sheet1", At: sheet.Ref{Row: 1, Col: 4}, Cells: [][]sheet.Cell{{{Formula: formula}}}})
			s.activeXLS().recalc(nil)
		}
		tc.fill = func(t *testing.T, d *ui.Driver) {
			label := "E2"
			if cycle {
				label = "Sheet1!E2"
			}
			if n, ok := d.A11yFind(a11y.RoleButton, label); !ok || n.States.Has(a11y.Disabled) {
				t.Fatal("reported formula error is missing")
			}
		}
		tc.confirm = i18n.T("shell.commands.close")
		tc.cancel = tc.confirm
		tc.checkUI = func(t *testing.T, s *Shell, _ *ui.Driver) {
			x := s.activeXLS()
			refs := x.advanced.formulaTools.errors
			if cycle {
				refs = x.advanced.calcDiagnostic.cycles
			}
			if len(refs) != 1 {
				t.Fatalf("diagnostic refs = %v", refs)
			}
			semanticEqual(t, "error row", refs[0].Row, 1)
			semanticEqual(t, "error col", refs[0].Col, 4)
		}
		cases = append(cases, tc)
	}
	create := semanticCase("formulas", "根据所选内容创建")
	create.setup = func(t *testing.T, s *Shell) { xlsSemanticSelect(t, s, "B1:C4") }
	create.fill = func(*testing.T, *ui.Driver) {}
	create.check = func(t *testing.T, m ribbonSemanticModel) {
		names := map[string]string{}
		for _, n := range m.book.DefinedNames() {
			names[n.Name] = n.Ref
		}
		semanticEqual(t, "Price range", names["Price"], "Sheet1!$B$2:$B$4")
		semanticEqual(t, "Count range", names["Count"], "Sheet1!$C$2:$C$4")
	}
	cases = append(cases, create)
	return cases
}
