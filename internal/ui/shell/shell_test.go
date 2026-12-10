package shell

import (
	"image/color"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/store"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/keys"
	"onepage-office/internal/ui/ribbon"
	"onepage-office/internal/ui/theme"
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
	t.Cleanup(s.ClosePDFs)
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
	click(t, d, a11y.RoleButton, i18n.T("ribbonview.moreCommands"))
	if last, ok := d.A11yFind(a11y.RoleButton, "冻结窗格"); !ok || last.Bounds.X+last.Bounds.W > 1024 {
		t.Fatalf("last ribbon button could not fit in the dropdown: %+v", last)
	}
}

func TestTabBarEmptySpaceHasNoScrollbar(t *testing.T) {
	s := newTestShell(t, kind.PDF)
	s.SetTheme("light")
	s.SetChrome(keys.Mac)
	d := ui.NewDriver(s.Draw, ui.DriverOptions{Width: 1400, Height: 900, Accessibility: true})
	d.Settle()
	tab, ok := d.A11yFind(a11y.RoleTab, s.ws.Active().Title)
	if !ok {
		t.Fatal("document tab missing")
	}
	add, ok := d.A11yFind(a11y.RoleButton, "新建标签")
	if !ok {
		t.Fatal("new tab button missing")
	}
	d.Move(geom.Pt(add.Bounds.X-8, theme.TabHeight/2))
	d.Advance(time.Second)
	image := d.Settle()
	for y := 0; y < theme.TabBarHeight-1; y++ {
		for x := int(tab.Bounds.X+tab.Bounds.W) + 8; x < int(add.Bounds.X)-1; x++ {
			if got := image.At(x, y); got != image.At(0, y) {
				t.Fatalf("unexpected drawing between tab and add button at (%d, %d): %v", x, y, got)
			}
		}
	}
}

func TestTabBarSeparatesOnlyIdleNeighbors(t *testing.T) {
	s := newTestShell(t, kind.PDF)
	docs := []*workspace.Doc{s.ws.Active(), s.ws.New(kind.XLS), s.ws.New(kind.DOC)}
	s.ws.Activate("home")
	s.SetTheme("light")
	d := ui.NewDriver(s.Draw, ui.DriverOptions{Width: 1400, Height: 900, Accessibility: true})
	d.Settle()
	var tabs []*a11y.Node
	for _, doc := range docs {
		tab, ok := d.A11yFind(a11y.RoleTab, doc.Title)
		if !ok {
			t.Fatalf("tab %q missing", doc.Title)
		}
		tabs = append(tabs, tab)
	}
	check := func(index int, want bool) {
		t.Helper()
		image := d.Settle()
		bounds := tabs[index].Bounds
		x, y := int(bounds.X)-1, int(bounds.Y+bounds.H/2)
		painted := false
		for px := x - 1; px <= x+1; px++ {
			pixel := color.RGBAModel.Convert(image.At(px, y)).(color.RGBA)
			if pixel.R >= 211 && pixel.R <= 215 && pixel.G >= 214 && pixel.G <= 218 && pixel.B >= 220 && pixel.B <= 224 {
				painted = true
			}
		}
		if painted != want {
			t.Errorf("separator before %q visible = %t, want %t", docs[index].Title, painted, want)
		}
	}
	check(0, false)
	check(1, true)
	check(2, true)
	d.Move(center(tabs[1].Bounds))
	check(1, false)
	check(2, false)
	d.Click(center(tabs[1].Bounds))
	d.Move(geom.Pt(800, 500))
	check(1, false)
	check(2, false)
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
