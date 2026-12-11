package shell

import (
	"testing"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/input"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/workspace"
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
