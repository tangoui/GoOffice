package shell

import (
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
	"onepage-office/internal/ui/widget"
)

func (x *xlsDocument) xlsThemeMenu() []widget.MenuItem {
	type preset struct {
		label        string
		palette      [6]string
		major, minor string
		strong       bool
	}
	presets := []preset{
		{"themeOffice", [6]string{"4472C4", "ED7D31", "A5A5A5", "FFC000", "5B9BD5", "70AD47"}, "Cambria", "Calibri", false},
		{"themeForest", [6]string{"386A41", "4F6354", "A56B28", "A54752", "467395", "655190"}, "Georgia", "Arial", false},
		{"themeGraphite", [6]string{"535F72", "805E6B", "737C4F", "996741", "546F73", "696184"}, "Arial", "Arial", true},
	}
	apply := func(label, icon string, op sheet.SetWorkbookTheme) widget.MenuItem {
		return widget.MenuItem{Label: label, Icon: icon, Run: func() { xlsToast(x.mutate(op)) }}
	}
	var themes, colors, fonts []widget.MenuItem
	for _, preset := range presets {
		title := i18n.T("sheet.dropdown." + preset.label)
		themes = append(themes, apply(title, "layout", sheet.SetWorkbookTheme{
			Palette: preset.palette, MajorFont: preset.major, MinorFont: preset.minor, AccentuatedLines: &preset.strong,
		}))
		colors = append(colors, apply(title, "fill", sheet.SetWorkbookTheme{Palette: preset.palette}))
		item := apply(preset.major+" / "+preset.minor, "text", sheet.SetWorkbookTheme{MajorFont: preset.major, MinorFont: preset.minor})
		fonts = append(fonts, item)
	}
	return []widget.MenuItem{
		{Label: i18n.T("sheet.dropdown.themes"), Icon: "layout", Sub: func() []widget.MenuItem { return themes }},
		{Label: i18n.T("sheet.dropdown.themeColors"), Icon: "fill", Sub: func() []widget.MenuItem { return colors }},
		{Label: i18n.T("sheet.dropdown.themeFonts"), Icon: "text", Sub: func() []widget.MenuItem { return fonts }},
		{Label: i18n.T("sheet.dropdown.themeEffects"), Icon: "shape", Sub: func() []widget.MenuItem {
			return []widget.MenuItem{
				apply(i18n.T("sheet.dropdown.themeLightLines"), "", sheet.SetWorkbookTheme{AccentuatedLines: xlsPtr(false)}),
				apply(i18n.T("sheet.dropdown.themeHeavyLines"), "", sheet.SetWorkbookTheme{AccentuatedLines: xlsPtr(true)}),
			}
		}},
	}
}
