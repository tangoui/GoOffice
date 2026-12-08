package shell

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"

	"gooffice/internal/command"
	"gooffice/internal/kind"
	"gooffice/internal/ribbon"
	"gooffice/internal/store"
	"gooffice/internal/theme"
	"gooffice/internal/workspace"
)

func newTestShell(t *testing.T, k kind.Kind) *Shell {
	t.Helper()
	st, warnings := store.Open(t.TempDir())
	if len(warnings) != 0 {
		t.Fatal(warnings)
	}
	ws := workspace.New()
	if k != kind.Home {
		ws.New(k)
	}
	reg := command.New()
	s := New(reg, ws, st)
	RegisterCommands(reg, s)
	return s
}

func TestEveryRibbonActionRegistered(t *testing.T) {
	s := newTestShell(t, kind.Home)
	for _, k := range []kind.Kind{kind.PDF, kind.XLS, kind.DOC, kind.PPT} {
		for _, action := range ribbon.Actions(k) {
			if _, ok := s.reg.Lookup(action); !ok {
				t.Errorf("%s action %s missing", k.Label(), action)
			}
		}
	}
}

func TestRibbonTabSwitch(t *testing.T) {
	s := newTestShell(t, kind.XLS)
	d := ui.NewDriver(s.Draw, ui.DriverOptions{Width: 1400, Height: 900, Accessibility: true})
	d.Settle()
	n, ok := d.A11yFind(a11y.RoleTab, "公式")
	if !ok {
		t.Fatal("formula tab missing")
	}
	d.Click(center(n.Bounds))
	d.Settle()
	for _, tab := range ribbon.For(kind.XLS) {
		if tab.Name == "公式" {
			assertRibbonButtons(t, d, tab.Items)
		}
	}
	if _, ok := d.A11yFind(a11y.RoleButton, "合并居中"); ok {
		t.Fatal("button from previous ribbon still shown")
	}
}

func assertRibbonButtons(t *testing.T, d *ui.Driver, items []ribbon.Item) {
	t.Helper()
	for _, item := range items {
		if item.Label != "" {
			if _, ok := d.A11yFind(a11y.RoleButton, item.Label); !ok {
				t.Errorf("ribbon item %q missing", item.Label)
			}
		}
		assertRibbonButtons(t, d, item.Children)
	}
}

func TestKindAccent(t *testing.T) {
	s := newTestShell(t, kind.PDF)
	s.SetTheme("light")
	if got := s.accent(); got != theme.Light().PDF {
		t.Errorf("PDF accent = %v", got)
	}
	s.ws.Activate("home")
	if got := s.accent(); got != theme.Light().Accent {
		t.Errorf("home accent = %v", got)
	}
}

func TestNarrowWindowNoOverlap(t *testing.T) {
	s := newTestShell(t, kind.XLS)
	d := ui.NewDriver(s.Draw, ui.DriverOptions{Width: 1024, Height: 680, Accessibility: true})
	d.Settle()
	first, _ := d.A11yFind(a11y.RoleButton, "粘贴")
	second, _ := d.A11yFind(a11y.RoleButton, "剪切")
	if first == nil || second == nil || first.Bounds.X+first.Bounds.W > second.Bounds.X {
		t.Fatal("neighboring ribbon buttons overlap")
	}
	d.Inject(input.Scroll{Pos: geom.Pt(800, 130), DX: 1500})
	d.Settle()
	if last, ok := d.A11yFind(a11y.RoleButton, "冻结窗格"); !ok || last.Bounds.X+last.Bounds.W > 1024 {
		t.Fatalf("last ribbon button could not scroll into view: %+v", last)
	}
}

func TestLongTitleEllipsis(t *testing.T) {
	s := newTestShell(t, kind.Home)
	path := filepath.Join(t.TempDir(), strings.Repeat("长ab😀", 30)+".pdf")
	if _, err := s.ws.Open(path); err != nil {
		t.Fatal(err)
	}
	d := ui.NewDriver(s.Draw, ui.DriverOptions{Width: 1400, Height: 900, Accessibility: true})
	d.Settle()
	tab, ok := d.A11yFind(a11y.RoleTab, filepath.Base(path))
	if !ok || tab.Bounds.W > theme.TabMaxWidth {
		t.Fatalf("unexpected document tab: %+v", tab)
	}
	if got := s.tabTitles[s.ws.Active().ID]; !strings.HasSuffix(got, "…") {
		t.Fatalf("title %q lacks ellipsis", got)
	}
	d.Move(center(tab.Bounds))
	d.Advance(610 * time.Millisecond)
	d.Settle()
	if _, ok := d.FindText(path); !ok {
		t.Error("hover tooltip omits the full path")
	}
}

func TestRibbonCollapse(t *testing.T) {
	s := newTestShell(t, kind.XLS)
	d := ui.NewDriver(s.Draw, ui.DriverOptions{Width: 1400, Height: 900, Accessibility: true})
	d.Settle()
	n, ok := d.A11yFind(a11y.RoleTab, "公式")
	if !ok {
		t.Fatal("formula tab missing")
	}
	pos := center(n.Bounds)
	d.Inject(input.Pointer{Kind: input.Move, Pos: pos})
	d.Inject(input.Pointer{Kind: input.Press, Pos: pos, Button: input.ButtonLeft, Clicks: 2})
	d.Inject(input.Pointer{Kind: input.Release, Pos: pos, Button: input.ButtonLeft, Clicks: 2})
	d.Settle()
	if _, ok := d.A11yFind(a11y.RoleButton, "插入函数"); ok {
		t.Error("double click left ribbon expanded")
	}
	d.Click(pos)
	d.Settle()
	if _, ok := d.A11yFind(a11y.RoleButton, "插入函数"); !ok {
		t.Error("single click did not expand ribbon")
	}
}

func center(r a11y.Rect) geom.Point {
	return geom.Pt(r.X+r.W/2, r.Y+r.H/2)
}
