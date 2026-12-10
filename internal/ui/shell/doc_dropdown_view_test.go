package shell

import (
	"testing"

	"github.com/tangoui/tango/sys/screen"
	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
)

func TestWordNavigationDropdown(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	d := driverFor(s)
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.view"))
	click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.navigationPane"))
	click(t, d, a11y.RoleMenuItem, i18n.T("doc.dropdown.placeRight"))
	if !s.flags["docSide"] || !s.activeDocument().outlineOnRight {
		t.Fatal("navigation pane did not move right")
	}
	click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.navigationPane"))
	click(t, d, a11y.RoleMenuItem, i18n.T("doc.dropdown.hidePane"))
	if s.flags["docSide"] {
		t.Fatal("navigation pane did not hide")
	}
}

func TestWordWindowArrangementModes(t *testing.T) {
	area := screen.Rect{X: -100, Y: 10, Width: 1100, Height: 680}
	for _, test := range []struct {
		mode string
		want screen.Rect
	}{
		{"horizontal", screen.Rect{X: -100, Y: 350, Width: 1100, Height: 340}},
		{"vertical", screen.Rect{X: 450, Y: 10, Width: 550, Height: 680}},
		{"cascade", screen.Rect{X: -68, Y: 42, Width: 1068, Height: 648}},
	} {
		if got := windowTiles(area, 2, test.mode)[1]; got != test.want {
			t.Errorf("%s arrangement = %+v, want %+v", test.mode, got, test.want)
		}
	}
}
