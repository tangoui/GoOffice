package shell

import (
	"testing"
	"time"

	"github.com/tangoui/tango/ui"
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
