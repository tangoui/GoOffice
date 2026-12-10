package shell

import (
	"testing"

	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/sheet"
)

func TestXLSToolsDropdowns(t *testing.T) {
	s := newTestShell(t, kind.XLS)
	d := driverFor(s)
	x := s.activeXLS()
	t.Cleanup(func() { _ = x.book.Close() })
	ws, view := x.current()
	for row, value := range []string{"Region", "North", "South", "North"} {
		if err := x.setCellInput(ws.Name(), sheet.Ref{Row: row}, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := view.GoTo(ws, "A1:A4"); err != nil {
		t.Fatal(err)
	}
	click(t, d, a11y.RoleTab, "工具")
	click(t, d, a11y.RoleButton, "拆分表格")
	click(t, d, a11y.RoleMenuItem, "拆分工作表…")
	click(t, d, a11y.RoleButton, "确定")
	group := x.book.Sheet("North")
	if group == nil || group.Cell(2, 0).Value.Str != "North" || group.Cell(0, 0).Value.Str != "Region" {
		t.Fatalf("North sheet was not split correctly: %v", group)
	}
}
