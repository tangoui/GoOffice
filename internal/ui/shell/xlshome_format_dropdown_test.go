package shell

import (
	"testing"

	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
)

func TestXLSStandardWidthDropdown(t *testing.T) {
	s := newTestShell(t, kind.XLS)
	d := driverFor(s)
	x := s.activeXLS()
	t.Cleanup(func() { _ = x.book.Close() })
	click(t, d, a11y.RoleButton, "行和列")
	click(t, d, a11y.RoleMenuItem, "标准列宽…")
	setXLSDataText(t, d, i18n.T("sheet.size.columnWidthCharacters"), "16.5")
	click(t, d, a11y.RoleButton, i18n.T("sheet.advanced.ok"))
	if got := x.book.ActiveSheet().ColWidth(5); got != 16.5 {
		t.Fatalf("default width = %v", got)
	}
}
