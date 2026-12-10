package shell

import (
	"testing"

	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
)

func TestTranslateUnconfiguredPrompts(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	d := driverFor(s)
	if err := s.reg.Run("d:translate"); err != nil {
		t.Fatal(err)
	}
	d.Settle()
	if _, ok := d.FindText(i18n.T("m6d.translationUnconfigured")); !ok {
		t.Fatal("translation dialog did not say the service was unconfigured")
	}
	click(t, d, a11y.RoleButton, i18n.T("m6d.openTranslationSettings"))
	if !s.settingsOpen || s.settingsTab != translationSettingsTab {
		t.Fatal("translation prompt did not open the translation settings")
	}
	if _, ok := d.A11yFind(a11y.RoleTextbox, i18n.T("m6d.translationURL")); !ok {
		t.Fatal("translation address does not have an accessible label")
	}
}
