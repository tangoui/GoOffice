package shell

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/ui/ribbon"
)

func TestXLSDataRibbonFilterAndValidation(t *testing.T) {
	s := newTestShell(t, kind.XLS)
	d := driverFor(s)
	x := s.activeXLS()
	t.Cleanup(func() { _ = x.book.Close() })
	ws, v := x.current()
	name := ws.Name()
	if err := x.mutate(
		sheet.SetCells{Sheet: name, Cells: [][]sheet.Cell{
			{{Value: sheet.Value{Kind: sheet.String, Str: "Status"}}},
			{{Value: sheet.Value{Kind: sheet.String, Str: "Yes"}}},
			{{Value: sheet.Value{Kind: sheet.String, Str: "No"}}},
		}},
		sheet.SetValidation{Sheet: name, Range: xlsRange(1, 0, 2, 0), Rule: &sheet.ValidationRule{Type: "list", Choices: []string{"Yes"}}},
		sheet.SetFilter{Sheet: name, Rng: xlsRange(0, 0, 2, 0), Col: 0, Allowed: []string{"Yes"}},
	); err != nil {
		t.Fatal(err)
	}
	click(t, d, a11y.RoleTab, "数据")
	click(t, d, a11y.RoleButton, "重新应用")
	if !ws.FilteredColumn(0) || ws.RowVisible(2) {
		t.Fatal("reapply dropped criteria")
	}
	click(t, d, a11y.RoleButton, "全部显示")
	if ws.FilteredColumn(0) || !ws.RowVisible(2) {
		t.Fatal("show all did not clear the criteria")
	}
	click(t, d, a11y.RoleButton, "有效性")
	click(t, d, a11y.RoleMenuItem, "圈释无效数据")
	if len(v.invalidCells) != 1 || v.invalidCells[0].Row != 2 {
		t.Fatalf("unexpected marks: %v", v.invalidCells)
	}
	click(t, d, a11y.RoleButton, "有效性")
	click(t, d, a11y.RoleMenuItem, "清除验证标识圈")
	if len(v.invalidCells) != 0 {
		t.Fatal("clear left a validation mark")
	}
	click(t, d, a11y.RoleButton, "有效性")
	click(t, d, a11y.RoleMenuItem, "有效性")
	if _, ok := d.A11yFind(a11y.RoleDialog, i18n.T("sheet.parity.validity")); !ok {
		t.Fatal("validity dialog did not open")
	}
}

func TestXLSDataRibbonDropdownList(t *testing.T) {
	s := newTestShell(t, kind.XLS)
	d := driverFor(s)
	x := s.activeXLS()
	t.Cleanup(func() { _ = x.book.Close() })
	click(t, d, a11y.RoleTab, "数据")
	click(t, d, a11y.RoleButton, "下拉列表")
	for _, value := range []string{"Open", "Closed"} {
		click(t, d, a11y.RoleTextbox, "列表项")
		d.Type(value)
		d.Settle()
		click(t, d, a11y.RoleButton, "添加")
	}
	click(t, d, a11y.RoleButton, i18n.T("sheet.advanced.ok"))
	choices, err := x.book.ValidationChoices("Sheet1", sheet.Ref{})
	if err != nil || len(choices) != 2 || choices[0] != "Open" || choices[1] != "Closed" {
		t.Fatalf("choices = %v, err = %v", choices, err)
	}
}

func TestXLSDataRibbonOutline(t *testing.T) {
	s := newTestShell(t, kind.XLS)
	d := driverFor(s)
	x := s.activeXLS()
	t.Cleanup(func() { _ = x.book.Close() })
	ws, v := x.current()
	if err := v.GoTo(ws, "A2:A3"); err != nil {
		t.Fatal(err)
	}
	d.Settle()
	click(t, d, a11y.RoleTab, "数据")
	click(t, d, a11y.RoleButton, "创建组")
	click(t, d, a11y.RoleMenuItem, "行")
	if groups := ws.OutlineGroups(true); len(groups) != 1 || groups[0].First != 1 || groups[0].Last != 2 {
		t.Fatalf("groups = %+v", groups)
	}
	click(t, d, a11y.RoleButton, "折叠 A4")
	if ws.RowVisible(1) || ws.RowVisible(2) {
		t.Fatal("collapsing left detail rows visible")
	}
	click(t, d, a11y.RoleButton, "展开 A4")
	if !ws.RowVisible(1) || !ws.RowVisible(2) {
		t.Fatal("expanding left detail rows hidden")
	}
	click(t, d, a11y.RoleButton, "取消组合")
	click(t, d, a11y.RoleMenuItem, "清除分级显示")
	if len(ws.OutlineGroups(true)) != 0 {
		t.Fatal("clear left row groups")
	}
}

func TestXLSDataRibbonExtractAndConsolidate(t *testing.T) {
	s := newTestShell(t, kind.XLS)
	d := driverFor(s)
	x := s.activeXLS()
	t.Cleanup(func() { _ = x.book.Close() })
	literal := func(value string) sheet.Cell { return sheet.Cell{Value: sheet.Value{Kind: sheet.String, Str: value}} }
	number := func(value float64) sheet.Cell { return sheet.Cell{Value: sheet.Value{Kind: sheet.Number, Num: value}} }
	if err := x.mutate(sheet.AddSheet{Name: "Reference"},
		sheet.SetCells{Sheet: "Sheet1", Cells: [][]sheet.Cell{{literal("a"), number(2)}, {literal("b"), number(3)}}},
		sheet.SetCells{Sheet: "Reference", Cells: [][]sheet.Cell{{literal("b"), number(4)}}},
	); err != nil {
		t.Fatal(err)
	}
	click(t, d, a11y.RoleTab, "数据")
	click(t, d, a11y.RoleButton, "合并计算")
	for _, value := range []string{"A1:B2", "Reference!A1:B1"} {
		setXLSDataText(t, d, "引用区域", value)
		click(t, d, a11y.RoleButton, "添加")
	}
	click(t, d, a11y.RoleButton, i18n.T("sheet.advanced.ok"))
	if got := x.book.Sheet("Sheet1").Cell(3, 1).Value.Num; got != 6 {
		t.Fatalf("consolidated B4 = %v", got)
	}
	click(t, d, a11y.RoleButton, "数据对比")
	click(t, d, a11y.RoleMenuItem, "提取唯一数据")
	setXLSDataText(t, d, "引用区域", "Reference!A1")
	click(t, d, a11y.RoleButton, i18n.T("sheet.advanced.ok"))
	result := x.book.ActiveSheet()
	if result.Name() != "数据对比" || result.Cell(0, 0).Value.Str != "a" || result.Cell(0, 1).Value.Num != 2 {
		t.Fatal("extract did not switch to a worksheet with the unique row")
	}
}

func setXLSDataText(t *testing.T, d *ui.Driver, label, value string) {
	t.Helper()
	if err := d.A11yPerform(a11y.RoleTextbox, label, a11y.SetValue, value); err != nil {
		t.Fatal(err)
	}
	d.Settle()
}

func TestXLSDataRibbonRecord(t *testing.T) {
	s := newTestShell(t, kind.XLS)
	d := driverFor(s)
	x := s.activeXLS()
	t.Cleanup(func() { _ = x.book.Close() })
	value := func(text string) sheet.Cell { return sheet.Cell{Value: sheet.Value{Kind: sheet.String, Str: text}} }
	if err := x.mutate(sheet.SetCells{Sheet: "Sheet1", Cells: [][]sheet.Cell{
		{value("Name"), value("Status")}, {value("Pear"), value("Open")}, {value("Apple"), value("Closed")},
	}}); err != nil {
		t.Fatal(err)
	}
	click(t, d, a11y.RoleTab, "数据")
	click(t, d, a11y.RoleButton, "查找录入")
	setXLSDataText(t, d, "查找值", "Apple")
	click(t, d, a11y.RoleButton, "下一条")
	setXLSDataText(t, d, "Status", "Open")
	click(t, d, a11y.RoleButton, i18n.T("sheet.advanced.ok"))
	if got := x.book.ActiveSheet().Cell(2, 1).Value.Str; got != "Open" {
		t.Fatalf("record status = %q", got)
	}
}

func TestXLSDataRibbonSubtotal(t *testing.T) {
	s := newTestShell(t, kind.XLS)
	d := driverFor(s)
	x := s.activeXLS()
	t.Cleanup(func() { _ = x.book.Close() })
	value := func(text string) sheet.Cell { return sheet.Cell{Value: sheet.Value{Kind: sheet.String, Str: text}} }
	num := func(n float64) sheet.Cell { return sheet.Cell{Value: sheet.Value{Kind: sheet.Number, Num: n}} }
	if err := x.mutate(sheet.SetCells{Sheet: "Sheet1", Cells: [][]sheet.Cell{
		{value("Group"), value("Sales")}, {value("A"), num(3)}, {value("A"), num(4)}, {value("B"), num(2)},
	}}); err != nil {
		t.Fatal(err)
	}
	click(t, d, a11y.RoleTab, "数据")
	click(t, d, a11y.RoleButton, "分类汇总")
	click(t, d, a11y.RoleButton, i18n.T("sheet.advanced.ok"))
	ws := x.book.ActiveSheet()
	if got := ws.Cell(3, 1); got.Formula != "SUBTOTAL(9,B2:B3)" || got.Value.Num != 7 {
		t.Fatalf("subtotal = %+v", got)
	}
	click(t, d, a11y.RoleButton, "分类汇总")
	click(t, d, a11y.RoleButton, "全部删除")
	if ws.Cell(3, 1).Formula != "" || ws.Cell(3, 1).Value.Num != 2 || len(ws.OutlineGroups(true)) != 0 {
		t.Fatal("remove all left subtotal rows or outline")
	}
}

func TestXLSDataRibbonRefreshAllQueries(t *testing.T) {
	s := newTestShell(t, kind.XLS)
	d := driverFor(s)
	x := s.activeXLS()
	t.Cleanup(func() { _ = x.book.Close() })
	path := filepath.Join(t.TempDir(), "sales.sqlite")
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("CREATE TABLE sales (total INTEGER); INSERT INTO sales VALUES (7)"); err != nil {
		t.Fatal(err)
	}
	source := sheet.QueryConnection{Driver: sheet.QuerySQLite, Database: path, Statement: "SELECT total FROM sales"}
	rows, err := source.Query(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	if err := sheet.SaveQueryConnection(s.st.DataDir(), "TestSales", source); err != nil {
		t.Fatal(err)
	}
	if err := x.mutate(sheet.AddSheet{Name: "Results"},
		sheet.WriteQuery{Sheet: "Results", Binding: sheet.QueryBinding{ID: "TestSales"}, Rows: rows}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE sales SET total=11"); err != nil {
		t.Fatal(err)
	}
	click(t, d, a11y.RoleTab, "数据")
	click(t, d, a11y.RoleButton, "数据管理")
	if _, ok := d.A11yFind(a11y.RoleDialog, "数据管理"); !ok {
		t.Fatal("data management did not open")
	}
	click(t, d, a11y.RoleButton, i18n.T("pdf.print.cancel"))
	click(t, d, a11y.RoleButton, "全部刷新")
	click(t, d, a11y.RoleMenuItem, "全部刷新")
	if got := x.book.Sheet("Results").Cell(1, 0).Value.Num; got != 11 {
		t.Fatalf("query on another sheet was not refreshed: %v", got)
	}
}

func TestXLSDataRibbonAISelection(t *testing.T) {
	s := newTestShell(t, kind.XLS)
	d := ui.NewDriver(s.Draw, ui.DriverOptions{Width: 1800, Height: 900, Accessibility: true})
	d.Settle()
	x := s.activeXLS()
	t.Cleanup(func() { _ = x.book.Close() })
	ws, v := x.current()
	data := []sheet.Cell{
		{Value: sheet.Value{Kind: sheet.String, Str: "Included"}},
		{Value: sheet.Value{Kind: sheet.String, Str: "Outside"}},
	}
	if err := x.mutate(sheet.SetCells{Sheet: ws.Name(), Cells: [][]sheet.Cell{data}}); err != nil {
		t.Fatal(err)
	}
	if err := v.GoTo(ws, "A1:A2"); err != nil {
		t.Fatal(err)
	}
	click(t, d, a11y.RoleTab, "数据")
	click(t, d, a11y.RoleButton, "AI 数据分析")
	if out := s.pdf.ai.output; !strings.Contains(out, "Included") || strings.Contains(out, "Outside") {
		t.Fatalf("AI context = %q", out)
	}
}

func TestXLSParityRibbonCapture(t *testing.T) {
	dir := os.Getenv("ONEPAGE_XLS_PARITY_CAPTURE_DIR")
	if dir == "" {
		t.Skip("capture directory is unset")
	}
	s := newTestShell(t, kind.XLS)
	d := ui.NewDriver(s.Draw, ui.DriverOptions{Width: 1800, Height: 900, Accessibility: true})
	d.Settle()
	x := s.activeXLS()
	t.Cleanup(func() { _ = x.book.Close() })
	for _, tab := range ribbon.For(kind.XLS) {
		click(t, d, a11y.RoleTab, i18n.T(tab.Name))
		if err := d.SavePNG(filepath.Join(dir, filepath.Ext(tab.Name)[1:]+".png")); err != nil {
			t.Fatal(err)
		}
	}
}
