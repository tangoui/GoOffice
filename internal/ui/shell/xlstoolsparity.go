package shell

import (
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/ui/widget"
)

func (s *Shell) xlsToolMenu(title string) []widget.MenuItem {
	switch title {
	case i18n.T("sheet.parity.macroSecurity"):
		if !s.MacrosAllowed() {
			return []widget.MenuItem{{Label: i18n.T("sheet.parity.macroManaged"), Disabled: true}}
		}
		var items []widget.MenuItem
		for _, option := range []struct {
			key     string
			disable bool
		}{
			{"macroPrompt", false}, {"macroDisable", true},
		} {
			items = append(items, widget.MenuItem{
				Label: i18n.T("sheet.parity." + option.key), Checked: s.macros.disabled == option.disable,
				Run: func() {
					settings := s.st.Settings()
					settings.UserDisableMacros = option.disable
					if err := s.st.SaveSettings(settings); err != nil {
						xlsToast(err)
						return
					}
					s.SetMacrosDisabled(option.disable)
				},
			})
		}
		return items
	case i18n.T("sheet.parity.addIns"):
		var items []widget.MenuItem
		if s.plugins.runner != nil && !s.st.Policy().DisablePlugins {
			for _, plugin := range s.plugins.items {
				for _, button := range plugin.Buttons {
					if button.AppliesTo(kind.XLS) {
						id := plugin.ID + "/" + button.ID
						items = append(items, widget.MenuItem{
							Label: button.Label(i18n.Locale()), Icon: "box", Run: func() { s.runPlugin(id) },
						})
					}
				}
			}
		}
		if len(items) == 0 {
			items = append(items, widget.MenuItem{Label: i18n.T("sheet.parity.noAddIns"), Disabled: true})
		}
		return items
	}
	return nil
}
