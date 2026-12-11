package shell

import (
	"fmt"
	"testing"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/input"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/core/workspace"
	"onepage-office/internal/ui/slideview"
)

func TestWordRibbonViewCommands(t *testing.T) {
	t.Run("zoom menu", func(t *testing.T) {
		s := newTestShell(t, kind.DOC)
		d := driverFor(s)
		defer d.Runner().Close()
		click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.view"))
		click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.zoom"))
		click(t, d, a11y.RoleMenuItem, "150%")
		if s.ws.Active().Zoom != 150 {
			t.Fatalf("zoom = %d, want 150", s.ws.Active().Zoom)
		}
	})
	t.Run("single page", func(t *testing.T) {
		s := newTestShell(t, kind.DOC)
		d := driverFor(s)
		defer d.Runner().Close()
		click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.view"))
		click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.twoPages"))
		click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.onePage"))
		if s.activeDocument().wordViewFlags.twoPages {
			t.Fatal("single page left the document in two-page view")
		}
	})
	t.Run("arrange only when a second window exists", func(t *testing.T) {
		s := newTestShell(t, kind.DOC)
		d := driverFor(s)
		defer d.Runner().Close()
		var arranged string
		s.pptWindows.arrangePPT = func(_ *workspace.Doc, mode string) { arranged = mode }
		click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.view"))
		click(t, d, a11y.RoleButton, i18n.T("slides.parity.arrangeWindows"))
		label := i18n.T("doc.dropdown.tileHorizontal")
		n, ok := d.A11yFind(a11y.RoleMenuItem, label)
		if !ok || !n.States.Has(a11y.Disabled) {
			t.Fatal("horizontal arrangement should be visible but disabled for one window")
		}
		other := workspace.New()
		if !other.Share(s.ws.Active()) {
			t.Fatal("could not create a second headless document view")
		}
		defer other.ForceClose(s.ws.Active().ID)
		d.Key(input.KeyEscape, 0)
		click(t, d, a11y.RoleButton, i18n.T("slides.parity.arrangeWindows"))
		click(t, d, a11y.RoleMenuItem, label)
		if arranged != "horizontal" {
			t.Fatalf("arrange callback = %q", arranged)
		}
	})
}

func TestPPTZoomMenuUsesSelectedPercentage(t *testing.T) {
	s := newTestShell(t, kind.PPT)
	d := driverFor(s)
	defer d.Runner().Close()
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.view"))
	click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.zoom"))
	click(t, d, a11y.RoleMenuItem, "25%")
	if got := s.ws.Active().Zoom; got != 25 {
		t.Fatalf("zoom = %d, want 25", got)
	}
}

func TestXLSRibbonContextualCommandsAreDisabled(t *testing.T) {
	s := newTestShell(t, kind.XLS)
	d := ui.NewDriver(s.Draw, ui.DriverOptions{Width: 1920, Height: 900, Scale: .5, Accessibility: true})
	d.Settle()
	defer d.Runner().Close()
	defer s.closeRibbonAuditFixture()
	for _, tc := range []struct{ tab, label string }{
		{"ribbon.tab.formulas", "sheet.parity.evaluateFormula"},
		{"ribbon.tab.insert", "sheet.m6.slicer"},
		{"ribbon.tab.data", "sheet.parity.expand"},
		{"ribbon.tab.data", "sheet.parity.collapse"},
	} {
		if s.ws.Active().RibbonTab != tc.tab {
			click(t, d, a11y.RoleTab, i18n.T(tc.tab))
		}
		label := i18n.T(tc.label)
		n, ok := d.A11yFind(a11y.RoleButton, label)
		if !ok || !n.States.Has(a11y.Disabled) {
			t.Errorf("%s should be visible but disabled", label)
		}
	}
}

func TestXLSRibbonFreezeRequiresRowsOrColumnsAboveSelection(t *testing.T) {
	s := newTestShell(t, kind.XLS)
	d := driverFor(s)
	defer d.Runner().Close()
	defer s.closeRibbonAuditFixture()
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.view"))
	click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.freezePanes"))
	for _, key := range []string{"ribbon.toolbar.freezePanes", "sheet.dropdown.freezeRow", "sheet.dropdown.freezeColumn"} {
		label := i18n.T(key)
		n, ok := d.A11yFind(a11y.RoleMenuItem, label)
		if !ok || !n.States.Has(a11y.Disabled) {
			t.Errorf("%s should be disabled at A1", label)
		}
	}
	click(t, d, a11y.RoleMenuItem, i18n.T("sheet.menus.freezeTopRow"))
	if rows, cols := s.activeXLS().book.ActiveSheet().Freeze(); rows != 1 || cols != 0 {
		t.Fatalf("freeze top row = %d,%d", rows, cols)
	}
}

func TestXLSRibbonOutlineCollapseUsesSelectedAxis(t *testing.T) {
	s := newTestShell(t, kind.XLS)
	d := ui.NewDriver(s.Draw, ui.DriverOptions{Width: 1920, Height: 900, Scale: .5, Accessibility: true})
	defer d.Runner().Close()
	defer s.closeRibbonAuditFixture()
	d.Settle()
	x := s.activeXLS()
	ws, view := x.current()
	if err := x.mutate(
		sheet.ModifyOutline{Sheet: ws.Name(), Mode: "group", Rows: true, First: 5, Last: 7},
		sheet.ModifyOutline{Sheet: ws.Name(), Mode: "group", First: 1, Last: 2},
	); err != nil {
		t.Fatal(err)
	}
	if err := view.GoTo(ws, "B1:C1"); err != nil {
		t.Fatal(err)
	}
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.data"))
	click(t, d, a11y.RoleButton, i18n.T("sheet.parity.collapse"))
	if ws.OutlineGroups(true)[0].Collapsed || !ws.OutlineGroups(false)[0].Collapsed {
		t.Fatal("collapse did not target the selected column group")
	}
}

func TestWordRibbonDeleteCurrentCommentNeedsSelectedComment(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	d := driverFor(s)
	defer d.Runner().Close()
	v := s.activeDocument()
	v.editor.Paste("Commented text")
	v.editor.SelectAll()
	id := v.editor.AddComment("Audit", "Test comment")
	if id < 0 {
		t.Fatal("could not add comment")
	}
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.review"))
	click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.deleteComment"))
	label := i18n.T("word.review.deleteCurrentComment")
	n, ok := d.A11yFind(a11y.RoleMenuItem, label)
	if !ok || !n.States.Has(a11y.Disabled) {
		t.Fatal("delete current comment should require a current comment")
	}
	d.Key(input.KeyEscape, 0)
	click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.next"))
	click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.deleteComment"))
	click(t, d, a11y.RoleMenuItem, label)
	if comments := v.editor.Document.Comments; len(comments) != 0 {
		t.Fatalf("comment remains after deletion: %v", comments)
	}
}

func TestPPTAnimationTimingRequiresSelectedEffect(t *testing.T) {
	s := newTestShell(t, kind.PPT)
	d := driverFor(s)
	defer d.Runner().Close()
	v := s.activePPT()
	if !v.insertText("Animated text", false) {
		t.Fatal("could not insert text")
	}
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.animations"))
	label := i18n.T("slides.ribbon.animationDelay")
	n, ok := d.A11yFind(a11y.RoleButton, label)
	if !ok || !n.States.Has(a11y.Disabled) {
		t.Fatal("delay should be disabled until the selected shape has an effect")
	}
	v.setAnimation(slideview.Effect{Kind: "entr", Preset: "1"})
	d.Settle()
	click(t, d, a11y.RoleButton, label)
	click(t, d, a11y.RoleMenuItem, fmt.Sprintf(i18n.T("slides.anim.s"), 1.0))
	if got := v.animation()[0].DelayMs; got != 1000 {
		t.Fatalf("delay = %d ms, want 1000", got)
	}
}
