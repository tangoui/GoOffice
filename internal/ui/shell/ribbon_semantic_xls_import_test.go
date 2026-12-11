package shell

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
)

func xlsSemanticImportCases() []ribbonSemanticCase {
	var cases []ribbonSemanticCase
	for _, tc := range []ribbonSemanticCase{
		semanticCase("data", "获取数据", "文本导入向导"),
		semanticCase("tools", "文本导入向导"),
	} {
		var path string
		tc.setup = func(t *testing.T, _ *Shell) {
			path = filepath.Join(t.TempDir(), "orders.txt")
			if err := os.WriteFile(path, []byte("Product|Units\nPear|17\nApple|23\n"), 0600); err != nil {
				t.Fatal(err)
			}
		}
		tc.fill = func(t *testing.T, d *ui.Driver) {
			semanticType(t, d, i18n.T("sheet.m6.textFile"), path)
			click(t, d, a11y.RoleCombobox, i18n.T("sheet.m6.delimiter"))
			click(t, d, a11y.RoleOption, i18n.T("sheet.m6.pipe"))
			semanticType(t, d, i18n.T("sheet.advanced.startingCell"), "E5")
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			ws := m.book.Sheet("Sheet1")
			semanticEqual(t, "imported headers", [2]string{ws.Cell(4, 4).Value.Str, ws.Cell(4, 5).Value.Str}, [2]string{"Product", "Units"})
			semanticEqual(t, "imported labels", [2]string{ws.Cell(5, 4).Value.Str, ws.Cell(6, 4).Value.Str}, [2]string{"Pear", "Apple"})
			semanticEqual(t, "imported amounts", [2]float64{ws.Cell(5, 5).Value.Num, ws.Cell(6, 5).Value.Num}, [2]float64{17, 23})
		}
		cases = append(cases, tc)
	}
	for _, tc := range []ribbonSemanticCase{
		semanticCase("data", "获取数据", "来自数据库", "SQLite"),
		semanticCase("data", "获取数据", "数据库查询"),
		semanticCase("data", "获取数据", "数据管理"),
		semanticCase("data", "数据管理"),
	} {
		manager := tc.button == "数据管理" || tc.path[len(tc.path)-1] == "数据管理"
		var database string
		tc.setup = func(t *testing.T, s *Shell) {
			database = filepath.Join(t.TempDir(), "orders.sqlite")
			db, err := sql.Open("sqlite3", database)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			if _, err := db.Exec("CREATE TABLE orders (units INTEGER); INSERT INTO orders VALUES (17), (23)"); err != nil {
				t.Fatal(err)
			}
			if manager {
				conn := sheet.QueryConnection{Driver: sheet.QuerySQLite, Database: database, Statement: "SELECT units FROM orders ORDER BY units"}
				if err := sheet.SaveQueryConnection(s.st.DataDir(), "RibbonOrders", conn); err != nil {
					t.Fatal(err)
				}
				xlsSemanticSelect(t, s, "A1", sheet.WriteQuery{
					Sheet: "Sheet1", Binding: sheet.QueryBinding{ID: "RibbonOrders", At: sheet.Ref{Row: 4, Col: 4}},
					Rows: [][]sheet.Cell{{{Value: sheet.Value{Kind: sheet.String, Str: "units"}}}, {{Value: sheet.Value{Kind: sheet.Number, Num: 1}}}},
				})
			}
		}
		tc.fill = func(t *testing.T, d *ui.Driver) {
			if manager {
				if n, ok := d.A11yFind(a11y.RoleCombobox, i18n.T("sheet.m6.databaseQuery")); !ok || n.States.Has(a11y.Disabled) {
					t.Fatal("saved query missing from data manager")
				}
				return
			}
			semanticType(t, d, i18n.T("sheet.m6.databaseFile"), database)
			semanticType(t, d, i18n.T("sheet.m6.sql"), "SELECT units FROM orders ORDER BY units")
			semanticType(t, d, i18n.T("sheet.advanced.startingCell"), "E5")
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			ws := m.book.Sheet("Sheet1")
			semanticEqual(t, "query header", ws.Cell(4, 4).Value.Str, "units")
			semanticEqual(t, "query results", [2]float64{ws.Cell(5, 4).Value.Num, ws.Cell(6, 4).Value.Num}, [2]float64{17, 23})
			bindings := m.book.Queries("Sheet1")
			if len(bindings) != 1 {
				t.Fatalf("query bindings = %v", bindings)
			}
			semanticEqual(t, "query anchor", bindings[0].At, sheet.Ref{Row: 4, Col: 4})
		}
		cases = append(cases, tc)
	}
	return cases
}
