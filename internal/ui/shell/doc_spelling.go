package shell

import (
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/ui/docview"
	"onepage-office/internal/ui/widget"
)

type wordSpelling struct {
	open        bool
	index       int
	replacement string
	issues      []docview.SpellingIssue
}

func (s *Shell) openWordSpelling(v *wordDocument) {
	v.review.spelling = wordSpelling{open: true, issues: v.editor.SpellingIssues()}
	if issues := v.review.spelling.issues; len(issues) > 0 {
		s.revealWordSelection(v, issues[0].Range)
	}
}

func (s *Shell) drawWordSpelling(c *ui.Context, v *wordDocument) {
	check := &v.review.spelling
	widget.Dialog(c, &widget.DialogSpec{
		Title: i18n.T("ribbon.toolbar.spelling"), Width: 440, Centered: true, OK: i18n.T("shell.commands.close"), NoCancel: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				if check.index >= len(check.issues) {
					label(c, i18n.T("word.spelling.noMoreSpellingIssuesFound"), 13, s.palette().Ink2)
					return
				}
				item := check.issues[check.index]
				label(c, item.Word, 15, s.palette().Err)
				wordTextField(c, i18n.T("word.spelling.replaceWith"), &check.replacement)
				ui.Row(c, func() {
					if ui.Button(c, i18n.T("word.spelling.ignore")).Clicked() {
						check.index++
						check.replacement = ""
						if check.index < len(check.issues) {
							s.revealWordSelection(v, check.issues[check.index].Range)
						}
					}
					if ui.Button(c, i18n.T("word.spelling.change")).Disabled(v.editor.Document.Settings.ReadOnly).Clicked() && strings.TrimSpace(check.replacement) != "" {
						v.editor.ReplaceMatch(item.Range, strings.TrimSpace(check.replacement))
						s.wordChanged(v)
						s.openWordSpelling(v)
					}
				}, layout.Gap(8))
			}, layout.Pad(16), layout.Gap(8))
		},
	}, &check.open)
}
