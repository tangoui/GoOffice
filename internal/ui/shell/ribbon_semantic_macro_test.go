package shell

import (
	"testing"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/macro"
)

func semanticMacroCase(tab, label string) ribbonSemanticCase {
	tc := semanticCase(tab, label)
	want := macro.Script{Name: "Ribbon audit", Source: "const value = 42;"}
	tc.fill = func(t *testing.T, d *ui.Driver) {
		semanticDialogButton(t, d, i18n.T("macro.new"))
		semanticType(t, d, i18n.T("macro.name"), want.Name)
		semanticType(t, d, i18n.T("macro.source"), want.Source)
	}
	tc.submit = func(t *testing.T, d *ui.Driver, apply bool) {
		key := "macro.back"
		if apply {
			key = "shell.commands.save"
		}
		semanticDialogButton(t, d, i18n.T(key))
		semanticDialogButton(t, d, i18n.T("shell.commands.close"))
	}
	tc.check = func(t *testing.T, m ribbonSemanticModel) {
		var data []byte
		switch {
		case m.word != nil:
			data = m.word.MacroData()
		case m.book != nil:
			data = m.book.MacroData()
		case m.deck != nil:
			data = m.deck.MacroData()
		}
		scripts, err := macro.DecodeScripts(data)
		if err != nil {
			t.Fatal(err)
		}
		if len(scripts) != 1 {
			t.Fatalf("stored macros = %v", scripts)
		}
		semanticEqual(t, "saved script", scripts[0], want)
	}
	return tc
}

func semanticMacroSecurityCase(label, checkbox string) ribbonSemanticCase {
	tc := semanticCase("tools", label)
	tc.fill = func(*testing.T, *ui.Driver) {}
	tc.submit = func(t *testing.T, d *ui.Driver, apply bool) {
		if apply {
			click(t, d, a11y.RoleCheckbox, i18n.T(checkbox))
		}
		semanticDialogButton(t, d, i18n.T("shell.commands.close"))
	}
	tc.checkUI = func(t *testing.T, s *Shell, _ *ui.Driver) {
		semanticEqual(t, "macros blocked", s.macros.disabled, true)
	}
	tc.checkCancel = func(t *testing.T, s *Shell) {
		semanticEqual(t, "macros setting after closing without edits", s.macros.disabled, false)
	}
	return tc
}
