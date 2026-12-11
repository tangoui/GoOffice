package shell

import (
	"path/filepath"
	"testing"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/input"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
)

func TestJapaneseSheetRibbonOverflowKeyboard(t *testing.T) {
	s := newTestShell(t, kind.Home)
	locale := i18n.Locale()
	t.Cleanup(func() { i18n.SetLocale(locale) })
	i18n.SetLocale("ja")
	s.OpenPaths([]string{filepath.Join("..", "..", "core", "sheet", "testdata", "basic.xlsx")})
	d := ui.NewDriver(s.Draw, ui.DriverOptions{Width: 1280, Height: 800, Accessibility: true})
	defer d.Runner().Close()
	d.Settle()

	name := i18n.T("ribbonview.moreCommands")
	d.Key(input.KeyAltLeft, input.ModAlt)
	d.Settle()
	typeKeyTip(d, ribbonTabKeyTip(d, i18n.T("ribbon.tab.home")))
	trigger, ok := d.A11yFind(a11y.RoleButton, name)
	if !ok || !trigger.States.Has(a11y.Focusable) || trigger.Shortcut == "" {
		t.Fatalf("missing keyboard-accessible overflow button: %v", trigger)
	}
	typeKeyTip(d, trigger.Shortcut)
	freeze, ok := d.A11yFind(a11y.RoleButton, i18n.T("ribbon.toolbar.freezePanes"))
	if !ok || freeze.Bounds.Y < (trigger.Bounds.Y+trigger.Bounds.H) || (freeze.Bounds.X+freeze.Bounds.W) > 1280 {
		t.Fatalf("freeze command is outside the overflow panel: %v", freeze)
	}
	d.Click(center(freeze.Bounds))
	d.Settle()
	topRow := i18n.T("sheet.menus.freezeTopRow")
	if n, ok := d.A11yFind(a11y.RoleMenuItemRadio, topRow); ok {
		if n.States.Has(a11y.Disabled) {
			t.Fatal("the current freeze preset should remain enabled in the overflow menu")
		}
	} else if _, ok := d.A11yFind(a11y.RoleMenuItem, topRow); !ok {
		t.Fatal("overflow command did not open its existing menu")
	}
	d.Key(input.KeyEscape, 0)
	d.Key(input.KeyEscape, 0)
	if _, ok := d.A11yFind(a11y.RoleDialog, name); ok {
		t.Error("Escape did not dismiss the overflow panel")
	}
}
