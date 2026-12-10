package shell

import (
	"testing"

	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/sheet"
)

func TestXLSReviewDropdowns(t *testing.T) {
	s := newTestShell(t, kind.XLS)
	d := driverFor(s)
	x := s.activeXLS()
	t.Cleanup(func() { _ = x.book.Close() })
	ws, view := x.current()
	at := sheet.Ref{}
	if err := x.mutate(sheet.SetSheetNote{Sheet: ws.Name(), At: at, Text: "Note"}); err != nil {
		t.Fatal(err)
	}
	click(t, d, a11y.RoleTab, "审阅")
	click(t, d, a11y.RoleButton, "显示批注")
	click(t, d, a11y.RoleMenuItem, "显示/隐藏批注")
	click(t, d, a11y.RoleButton, "显示批注")
	if !view.visibleNotes[at] {
		t.Fatal("the note did not become visible")
	}
	click(t, d, a11y.RoleMenuItemRadio, "显示/隐藏批注")
	if view.visibleNotes[at] {
		t.Fatal("the note did not hide")
	}
	click(t, d, a11y.RoleButton, "重置批注")
	click(t, d, a11y.RoleMenuItem, "重置所有批注")
	if text := x.book.SheetNote(ws.Name(), at); text != "Note" {
		t.Fatalf("reset changed note text to %q", text)
	}
	click(t, d, a11y.RoleButton, "朗读")
	click(t, d, a11y.RoleMenuItem, "显示朗读工具栏")
	if _, ok := d.A11yFind(a11y.RoleButton, "开始朗读"); !ok {
		t.Fatal("speech toolbar did not appear")
	}
}
