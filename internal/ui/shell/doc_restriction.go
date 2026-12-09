package shell

import (
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"gooffice/internal/ui/widget"
)

func (s *Shell) drawWordRestriction(c *ui.Context, v *wordDocument) {
	doc := v.editor.Document
	action, hint := "启用保护", "启用后，此文档以只读方式打开。仍可查看、复制和打印内容。"
	if doc.Settings.ReadOnly {
		action, hint = "停止保护", "此文档已限制编辑。停止保护后可以继续编辑。"
	}
	widget.Dialog(c, &widget.DialogSpec{
		Title: "限制编辑", Width: 420, Centered: true, OK: action,
		Body: func(c *ui.Context, _ int) {
			ui.Paragraph(c, hint).Size(13).Color(s.palette().Ink2).Layout(layout.Pad(16))
		},
		OnOK: func() bool {
			if !v.editor.SetReadOnly(!doc.Settings.ReadOnly) {
				widget.Toast("请在设置保护密码的应用中解除密码")
				return false
			}
			s.wordChanged(v)
			return true
		},
	}, &v.review.restrictOpen)
}
