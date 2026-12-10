package shell

import (
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/ui/widget"
)

func (s *Shell) drawWordRestriction(c *ui.Context, v *wordDocument) {
	doc := v.editor.Document
	action, hint := i18n.T("word.restriction.startProtection"), i18n.T("word.restriction.protectionOpensThisDocumentInReadOnlyMode")
	if doc.Settings.ReadOnly {
		action, hint = i18n.T("word.restriction.stopProtection"), i18n.T("word.restriction.editingIsRestrictedInThisDocumentStopProtection")
	}
	widget.Dialog(c, &widget.DialogSpec{
		Title: i18n.T("ribbon.toolbar.restrictEditing"), Width: 420, Centered: true, OK: action,
		Body: func(c *ui.Context, _ int) {
			ui.Paragraph(c, hint).Size(13).Color(s.palette().Ink2).Layout(layout.Pad(16))
		},
		OnOK: func() bool {
			if !v.editor.SetReadOnly(!doc.Settings.ReadOnly) {
				widget.Toast(i18n.T("word.restriction.removeThePasswordInTheAppThatSet"))
				return false
			}
			s.wordChanged(v)
			return true
		},
	}, &v.review.restrictOpen)
}
