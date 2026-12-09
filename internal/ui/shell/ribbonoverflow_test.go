package shell

import (
	"path/filepath"
	"testing"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/input"

	"gooffice/internal/core/i18n"
	"gooffice/internal/core/kind"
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
	trigger, ok := d.A11yFind(a11y.RoleButton, name)
	if !ok || !trigger.States.Has(a11y.Focusable) || len(trigger.Shortcut) != 2 {
		t.Fatalf("missing keyboard-accessible overflow button: %v", trigger)
	}
	digits := []input.Key{input.Key0, input.Key1, input.Key2, input.Key3, input.Key4, input.Key5, input.Key6, input.Key7, input.Key8, input.Key9}
	for _, digit := range trigger.Shortcut {
		d.Key(digits[digit-'0'], 0)
	}
	freeze, ok := d.A11yFind(a11y.RoleButton, i18n.T("ribbon.toolbar.freezePanes"))
	if !ok || freeze.Bounds.Y < (trigger.Bounds.Y+trigger.Bounds.H) || (freeze.Bounds.X+freeze.Bounds.W) > 1280 {
		t.Fatalf("freeze command is outside the overflow panel: %v", freeze)
	}
	d.Click(center(freeze.Bounds))
	d.Settle()
	if _, ok := d.A11yFind(a11y.RoleMenuItem, i18n.T("sheet.menus.freezeTopRow")); !ok {
		t.Fatal("overflow command did not open its existing menu")
	}
	d.Key(input.KeyEscape, 0)
	d.Key(input.KeyEscape, 0)
	if _, ok := d.A11yFind(a11y.RoleDialog, name); ok {
		t.Error("Escape did not dismiss the overflow panel")
	}
}
