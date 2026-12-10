package docview

import "onepage-office/internal/core/ooxml/docx"

func (e *Editor) ApplyTheme(preset docx.ThemePreset) {
	if e.Document.Settings.ReadOnly {
		return
	}
	before := e.Document.ThemePart()
	after := e.Document.AddTheme(preset)
	e.apply([]action{{changed: []int{0}, apply: func(undo bool) {
		if undo {
			e.Document.UseTheme(before)
		} else {
			e.Document.UseTheme(after)
		}
	}}}, e.Selection, timeZero)
}
