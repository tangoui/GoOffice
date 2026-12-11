package shell

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
)

func xlsSemanticBatchCases() []ribbonSemanticCase {
	var cases []ribbonSemanticCase
	for _, tab := range []string{"home", "tools"} {
		path := func(control, label string) ribbonSemanticCase {
			if tab == "home" {
				return semanticCase(tab, "工作表", control, label)
			}
			return semanticCase(tab, control, label)
		}
		for _, label := range []string{"合并工作表…", "合并区域数据…"} {
			regions := label == "合并区域数据…"
			merge := path("合并表格", label)
			merge.setup = func(t *testing.T, s *Shell) {
				xlsSemanticSelect(t, s, "A1:C4", sheet.AddSheet{Name: "Warehouse"}, sheet.SetCells{
					Sheet: "Warehouse", Cells: [][]sheet.Cell{
						{{Value: sheet.Value{Kind: sheet.String, Str: "Warehouse row"}}, {Value: sheet.Value{Kind: sheet.Number, Num: 22}}},
						{{Value: sheet.Value{Kind: sheet.String, Str: "Second warehouse row"}}, {Value: sheet.Value{Kind: sheet.Number, Num: 24}}},
					},
				})
				s.activeXLS().recalc(nil)
				semanticEqual(t, "source formula cache", s.activeXLS().book.Sheet("Sheet1").Cell(3, 2).Value.Num, 5.0)
			}
			merge.fill = func(t *testing.T, d *ui.Driver) {
				if regions {
					semanticType(t, d, i18n.T("sheet.advanced.dataRange"), "A2:B2")
				}
				semanticType(t, d, i18n.T("sheet.advanced.newWorksheet"), "Merged audit")
			}
			merge.check = func(t *testing.T, m ribbonSemanticModel) {
				ws := m.book.Sheet("Merged audit")
				if ws == nil {
					t.Fatal("merged worksheet missing")
				}
				if regions {
					semanticEqual(t, "first copied range", ws.Cell(0, 0).Value.Str, "Apple 中文")
					semanticEqual(t, "second copied range", ws.Cell(1, 0).Value.Str, "Second warehouse row")
					semanticEqual(t, "second range amount", ws.Cell(1, 1).Value.Num, 24.0)
					semanticEqual(t, "end of range", ws.Cell(2, 0).Value.Kind, sheet.Empty)
				} else {
					semanticEqual(t, "first sheet header", ws.Cell(0, 0).Value.Str, "Product")
					semanticEqual(t, "first sheet last amount", ws.Cell(3, 2).Value.Num, 5.0)
					semanticEqual(t, "second sheet starts on row five", ws.Cell(4, 0).Value.Str, "Warehouse row")
					semanticEqual(t, "second sheet last amount", ws.Cell(5, 1).Value.Num, 24.0)
				}
			}
			cases = append(cases, merge)
		}
		split := path("拆分表格", "拆分工作表…")
		split.fill = func(t *testing.T, d *ui.Driver) {
			semanticType(t, d, i18n.T("sheet.advanced.dataRange"), "A1:B4")
			semanticType(t, d, i18n.T("sheet.dropdown.splitColumn"), "A")
		}
		split.check = func(t *testing.T, m ribbonSemanticModel) {
			apple, pear := m.book.Sheet("Apple 中文"), m.book.Sheet("Pear")
			if apple == nil || pear == nil {
				t.Fatal("group worksheets missing")
			}
			semanticEqual(t, "Apple header", apple.Cell(0, 0).Value.Str, "Product")
			semanticEqual(t, "Apple rows", [2]string{apple.Cell(1, 0).Value.Str, apple.Cell(2, 0).Value.Str}, [2]string{"Apple 中文", "Apple 中文"})
			semanticEqual(t, "Pear price", pear.Cell(1, 1).Value.Num, 5.0)
			semanticEqual(t, "end of Pear group", pear.Cell(2, 0).Value.Kind, sheet.Empty)
		}
		cases = append(cases, split)
		export := path("拆分表格", "拆分工作簿…")
		var folder string
		export.setup = func(t *testing.T, s *Shell) {
			folder = t.TempDir()
			s.pdf.output = func(string, string, bool) (string, error) { return folder, nil }
			xlsSemanticSelect(t, s, "A1:C4", sheet.AddSheet{Name: "Excluded"})
		}
		export.fill = func(t *testing.T, d *ui.Driver) { click(t, d, a11y.RoleCheckbox, "Excluded") }
		export.checkUI = func(t *testing.T, _ *Shell, _ *ui.Driver) {
			files, err := os.ReadDir(folder)
			if err != nil {
				t.Fatal(err)
			}
			if len(files) != 1 || files[0].Name() != "Sheet1.xlsx" {
				t.Fatalf("exported files = %v", files)
			}
			w, err := sheet.Open(t.Context(), filepath.Join(folder, files[0].Name()))
			if err != nil {
				t.Fatal(err)
			}
			defer w.Close()
			semanticEqual(t, "exported sheet count", len(w.Sheets()), 1)
			semanticEqual(t, "preserved formula", w.Sheet("Sheet1").Cell(3, 2).Formula, "SUM(C2:C3)")
		}
		export.checkCancel = func(t *testing.T, _ *Shell) {
			files, err := os.ReadDir(folder)
			if err != nil || len(files) != 0 {
				t.Fatalf("cancel exported %v: %v", files, err)
			}
		}
		cases = append(cases, export)
	}
	return cases
}
