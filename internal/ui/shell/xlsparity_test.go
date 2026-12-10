package shell

import (
	"testing"

	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/sheet"
)

func TestXLSHomeParityMenus(t *testing.T) {
	s := newTestShell(t, kind.XLS)
	d := driverFor(s)
	x := s.activeXLS()
	t.Cleanup(func() { _ = x.book.Close() })
	click(t, d, a11y.RoleButton, "文字方向")
	click(t, d, a11y.RoleMenuItem, "竖排文字")
	if x.activeStyle().TextRotation != 255 {
		t.Fatal("vertical text was not applied")
	}
	click(t, d, a11y.RoleButton, "单元格")
	click(t, d, a11y.RoleMenuItem, "插入单元格…")
	if !x.structure.open {
		t.Fatal("insert cells did not open")
	}
	x.structure.open = false
	d.Settle()
	click(t, d, a11y.RoleButton, "行和列")
	click(t, d, a11y.RoleMenuItem, "行高…")
	if !x.size.open {
		t.Fatal("row height did not open")
	}
	x.size.open = false
	d.Settle()
	click(t, d, a11y.RoleButton, "工作表")
	click(t, d, a11y.RoleMenuItem, "插入工作表")
	if len(x.book.Sheets()) != 2 || x.book.ActiveSheet().Name() == "Sheet1" {
		t.Fatal("insert worksheet did not switch to the new sheet")
	}
}

func TestXLSPageReviewViewParity(t *testing.T) {
	s := newTestShell(t, kind.XLS)
	d := driverFor(s)
	x := s.activeXLS()
	t.Cleanup(func() { _ = x.book.Close() })
	ws, v := x.current()
	name := ws.Name()
	if err := x.setCellInput(name, sheet.Ref{Row: 1, Col: 1}, "简体中文"); err != nil {
		t.Fatal(err)
	}
	if err := v.GoTo(ws, "B2"); err != nil {
		t.Fatal(err)
	}
	click(t, d, a11y.RoleTab, "页面")
	click(t, d, a11y.RoleButton, "插入分页符")
	if settings := ws.PrintSettings(); len(settings.RowBreaks) != 1 || settings.RowBreaks[0] != 1 {
		t.Fatalf("page breaks = %v", settings.RowBreaks)
	}
	click(t, d, a11y.RoleButton, "分页预览")
	if !v.pageBreakPreview || len(v.breakPages) < 1 {
		t.Fatal("page break boundaries not visible")
	}
	click(t, d, a11y.RoleTab, "审阅")
	click(t, d, a11y.RoleButton, "显示所有批注")
	if !v.showNotes {
		t.Fatal("review did not enable notes")
	}
	click(t, d, a11y.RoleButton, "简繁转换")
	click(t, d, a11y.RoleMenuItem, "繁体中文")
	if got := ws.Cell(1, 1).Value.Str; got != "簡體中文" {
		t.Fatalf("converted text = %s", got)
	}
	if err := x.mutate(sheet.AddSheet{Name: "Hidden"}, sheet.SetSheetVisible{Name: "Hidden"}); err != nil {
		t.Fatal(err)
	}
	click(t, d, a11y.RoleTab, "视图")
	click(t, d, a11y.RoleButton, "阅读模式")
	if !v.reading {
		t.Fatal("reading mode did not activate")
	}
	click(t, d, a11y.RoleButton, "取消隐藏…")
	click(t, d, a11y.RoleMenuItem, "Hidden")
	if !x.book.SheetVisible("Hidden") {
		t.Fatal("hidden worksheet was not restored")
	}
}
