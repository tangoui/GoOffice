package shell

import (
	"testing"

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
