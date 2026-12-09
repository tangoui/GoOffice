package shell

import (
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"gooffice/internal/ui/docview"
	"gooffice/internal/ui/widget"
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
		Title: "拼写检查", Width: 440, Centered: true, OK: "关闭", NoCancel: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				if check.index >= len(check.issues) {
					label(c, "未发现其他拼写问题", 13, s.palette().Ink2)
					return
				}
				item := check.issues[check.index]
				label(c, item.Word, 15, s.palette().Err)
				wordTextField(c, "替换为", &check.replacement)
				ui.Row(c, func() {
					if ui.Button(c, "忽略").Clicked() {
						check.index++
						check.replacement = ""
						if check.index < len(check.issues) {
							s.revealWordSelection(v, check.issues[check.index].Range)
						}
					}
					if ui.Button(c, "更改").Disabled(v.editor.Document.Settings.ReadOnly).Clicked() && strings.TrimSpace(check.replacement) != "" {
						v.editor.ReplaceMatch(item.Range, strings.TrimSpace(check.replacement))
						s.wordChanged(v)
						s.openWordSpelling(v)
					}
				}, layout.Gap(8))
			}, layout.Pad(16), layout.Gap(8))
		},
	}, &check.open)
}
