package shell

import (
	"slices"
	"testing"

	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/kind"
)

func TestSheetTabsOps(t *testing.T) {
	s := newTestShell(t, kind.XLS)
	driver := driverFor(s)
	x := s.activeXLS()
	t.Cleanup(func() { _ = x.book.Close() })
	click(t, driver, a11y.RoleButton, "新建工作表")
	if got := x.book.ActiveSheet().Name(); got != "Sheet2" {
		t.Fatalf("new active tab = %s", got)
	}
	if err := x.renameSheet("Sheet2", "四季度"); err != nil {
		t.Fatal(err)
	}
	if err := x.colorSheet("四季度", "1F9D55"); err != nil {
		t.Fatal(err)
	}
	if err := x.moveSheet("四季度", 0); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(x.sheetNames(), []string{"四季度", "Sheet1"}) || x.book.TabColor("四季度") != "1F9D55" {
		t.Fatalf("ordered tabs = %v, color = %q", x.sheetNames(), x.book.TabColor("四季度"))
	}
	driver.Settle()
	click(t, driver, a11y.RoleTab, "Sheet1")
	if got := x.book.ActiveSheet().Name(); got != "Sheet1" {
		t.Fatalf("clicked active tab = %s", got)
	}
	if err := x.deleteSheet("Sheet1"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(x.sheetNames(), []string{"四季度"}) || x.book.ActiveSheet().Name() != "四季度" {
		t.Fatalf("tabs after deletion = %v, active %s", x.sheetNames(), x.book.ActiveSheet().Name())
	}
	if err := x.duplicateSheet("四季度", 1); err != nil {
		t.Fatal(err)
	}
	if err := x.hideSheet("四季度 (2)"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(x.sheetNames(), []string{"四季度"}) || x.book.ActiveSheet().Name() != "四季度" {
		t.Fatalf("tabs after hiding copy = %v, active %s", x.sheetNames(), x.book.ActiveSheet().Name())
	}
	if err := x.revealSheets(); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(x.sheetNames(), []string{"四季度", "四季度 (2)"}) {
		t.Fatalf("tabs after unhiding = %v", x.sheetNames())
	}
}
