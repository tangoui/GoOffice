package shell

import (
	"testing"

	"github.com/tangoui/tango/ui/a11y"

	"gooffice/internal/core/i18n"
	"gooffice/internal/core/kind"
	"gooffice/internal/core/store"
)

func TestSwitchLocaleRedraws(t *testing.T) {
	previous := i18n.Locale()
	t.Cleanup(func() { i18n.SetLocale(previous) })
	i18n.SetLocale("zh-CN")
	s := newTestShell(t, kind.Home)
	s.openSettings(0)
	d := driverFor(s)
	click(t, d, a11y.RoleCombobox, "语言")
	click(t, d, a11y.RoleOption, "English")
	if _, ok := d.A11yFind(a11y.RoleDialog, "Settings"); !ok {
		t.Fatalf("settings did not redraw in English:\n%s", d.AccessibilityTree().Dump())
	}
	if _, ok := d.A11yFind(a11y.RoleCombobox, "Language"); !ok {
		t.Fatal("language control did not redraw in English")
	}
	reopened, warnings := store.Open(s.st.DataDir())
	if len(warnings) != 0 || reopened.Settings().Locale != "en" {
		t.Fatalf("stored locale = %q, warnings = %v", reopened.Settings().Locale, warnings)
	}
}
