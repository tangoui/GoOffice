package docview

import "onepage-office/internal/core/ooxml/docx"

func (e *Editor) ApplyTheme(preset docx.ThemePreset) {
	if e.Document.Settings.ReadOnly {
		return
	}
	e.useTheme(e.Document.AddTheme(preset))
}

func (e *Editor) ApplyThemeScheme(preset docx.ThemePreset, fonts bool) error {
	if e.Document.Settings.ReadOnly {
		return nil
	}
	part, err := e.Document.AddThemeScheme(preset, fonts)
	if err != nil {
		return err
	}
	e.useTheme(part)
	return nil
}

func (e *Editor) useTheme(after string) {
	before := e.Document.ThemePart()
	e.apply([]action{{changed: []int{0}, apply: func(undo bool) {
		if undo {
			e.Document.UseTheme(before)
		} else {
			e.Document.UseTheme(after)
		}
	}}}, e.Selection, timeZero)
}
