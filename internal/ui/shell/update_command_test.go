package shell

import (
	"testing"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
)

func TestCheckUpdateCommandOpensAbout(t *testing.T) {
	s := newTestShell(t, kind.Home)
	if got := settingSections()[aboutSettingsTab][0]; got != i18n.T("settings.about") {
		t.Fatalf("aboutSettingsTab points at %q", got)
	}
	if err := s.reg.Run("checkupdate"); err != nil {
		t.Fatal(err)
	}
	if !s.settingsOpen || s.settingsTab != aboutSettingsTab {
		t.Fatalf("settingsOpen=%v tab=%d", s.settingsOpen, s.settingsTab)
	}
}
