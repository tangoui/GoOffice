package shell

import (
	"testing"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"

	"onepage-office/internal/core/kind"
	"onepage-office/internal/ui/keys"
)

type fakeFrame struct {
	state ui.WindowState
	moves int
}

func (f *fakeFrame) FrameInfo() ui.WindowFrameInfo   { return ui.WindowFrameInfo{State: f.state} }
func (f *fakeFrame) SetWindowState(s ui.WindowState) { f.state = s }
func (f *fakeFrame) CloseWindow()                    {}
func (f *fakeFrame) StartWindowMove()                { f.moves++ }

func TestTabBarDoubleClickTogglesMaximize(t *testing.T) {
	s := &Shell{}
	f := &fakeFrame{state: ui.WindowNormal}
	press := ui.Interaction{PressedNow: true}
	s.tabBarDrag(press, f)
	if f.moves != 1 || f.state != ui.WindowNormal {
		t.Fatalf("single press: moves=%d state=%v", f.moves, f.state)
	}
	s.tabBarDrag(press, f)
	if f.state != ui.WindowMaximized {
		t.Fatalf("double click did not maximize: %v", f.state)
	}
	s.tabBarDrag(press, f)
	s.tabBarDrag(press, f)
	if f.state != ui.WindowNormal {
		t.Fatalf("second double click did not restore: %v", f.state)
	}
	s.tabBarPressAt = time.Now().Add(-time.Second)
	s.tabBarDrag(press, f)
	if f.state != ui.WindowNormal {
		t.Fatalf("slow second press toggled: %v", f.state)
	}
}

// 用户在标签栏右侧空白处双击（截图红框位置）应能最大化窗口。
func TestTabBarBlankAreaDoubleClickMaximizes(t *testing.T) {
	for _, chrome := range []keys.Platform{keys.Mac, keys.Win} {
		s := newTestShell(t, kind.Home)
		s.ws.New(kind.DOC)
		s.ws.New(kind.XLS)
		s.chrome = chrome
		f := &fakeFrame{state: ui.WindowNormal}
		s.testFrame = f
		d := driverFor(s)
		list, ok := d.A11yFind(a11y.RoleTabList, "")
		if !ok {
			t.Fatal("tab list not found")
		}
		end := list.Bounds.X + list.Bounds.W
		for _, x := range []float32{end + 10, end + 300, 1200} {
			p := geom.Pt(x, 18)
			d.Click(p)
			d.Click(p)
			d.Settle()
			if f.state != ui.WindowMaximized {
				t.Fatalf("chrome %v x=%v: double click state=%v moves=%d", chrome, x, f.state, f.moves)
			}
			f.state = ui.WindowNormal
			s.tabBarPressAt = time.Time{}
		}
		// 标签本身仍可点击切换。
		tabs := d.A11yFindAll(a11y.RoleTab, "")
		if len(tabs) < 3 {
			t.Fatalf("tabs=%d", len(tabs))
		}
		b := tabs[1].Bounds
		d.Click(geom.Pt(b.X+b.W/2, b.Y+b.H/2))
		d.Settle()
		if got := s.ws.Active(); got == nil || got != s.ws.Docs()[1] {
			t.Fatalf("chrome %v: clicking tab 1 did not activate it", chrome)
		}
	}
}
