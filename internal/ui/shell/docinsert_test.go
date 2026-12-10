package shell

import (
	"testing"

	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/docx"
)

func TestInsertTableAndContextTab(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	driver := driverFor(s)
	click(t, driver, a11y.RoleTab, "插入")
	click(t, driver, a11y.RoleButton, "表格")
	click(t, driver, a11y.RoleMenuItem, i18n.T("word.insert.insertTable2"))
	click(t, driver, a11y.RoleButton, "3 行 × 4 列")
	if _, ok := driver.A11yFind(a11y.RoleTab, "表格工具"); !ok {
		t.Fatal("contextual tab was not shown after inserting a table")
	}
	e := s.activeDocument().editor
	table, ok := e.Document.Body[1].(*docx.Table)
	if !ok || len(table.Rows) != 3 || len(table.Rows[0].Cells) != 4 {
		t.Fatalf("table = %#v", e.Document.Body)
	}
}
