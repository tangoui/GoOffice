package shell

import (
	"slices"
	"testing"

	"github.com/tangoui/tango/sys/screen"
	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/kind"
)

func TestXLSViewDropdowns(t *testing.T) {
	s := newTestShell(t, kind.XLS)
	d := driverFor(s)
	x := s.activeXLS()
	t.Cleanup(func() { _ = x.book.Close() })
	click(t, d, a11y.RoleTab, "视图")
	click(t, d, a11y.RoleButton, "阅读模式")
	click(t, d, a11y.RoleMenuItem, "更多颜色…")
	setXLSDataText(t, d, "颜色（RGB 十六进制）", "336699")
	click(t, d, a11y.RoleButton, "确定")
	_, view := x.current()
	if !view.reading || view.readingTint != "336699" {
		t.Fatalf("reading state = %v, %q", view.reading, view.readingTint)
	}
	node, found := d.A11yFind(a11y.RoleButton, "重排窗口")
	if !found || !node.States.Has(a11y.Disabled) {
		t.Fatal("arrange must be disabled with fewer than two workbook windows")
	}
	s.xlsArrangeAvailable = func() bool { return true }
	var modes []xlsWindowLayout
	s.xlsArrangeWindows = func(mode xlsWindowLayout) { modes = append(modes, mode) }
	d.Settle()
	for _, label := range []string{"水平平铺", "垂直平铺", "层叠"} {
		click(t, d, a11y.RoleButton, "重排窗口")
		click(t, d, a11y.RoleMenuItem, label)
	}
	if !slices.Equal(modes, []xlsWindowLayout{xlsWindowHorizontal, xlsWindowVertical, xlsWindowCascade}) {
		t.Fatalf("arrange operations = %v", modes)
	}
}

func TestArrangeXLSWindows(t *testing.T) {
	area := screen.Rect{X: 10, Y: 20, Width: 1201, Height: 801}
	for _, mode := range []xlsWindowLayout{xlsWindowHorizontal, xlsWindowVertical, xlsWindowCascade} {
		tiles := arrangeXLSWindows(area, 3, mode)
		if len(tiles) != 3 || tiles[0].X != area.X || tiles[0].Y != area.Y {
			t.Fatalf("arrangement %d returned %v", mode, tiles)
		}
		last := tiles[2]
		if last.X+last.Width != area.X+area.Width || last.Y+last.Height != area.Y+area.Height {
			t.Fatalf("arrangement %d leaves boundaries uncovered: %v", mode, tiles)
		}
	}
}
