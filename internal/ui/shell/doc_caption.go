package shell

import (
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"gooffice/internal/ui/widget"
)

type wordCaption struct {
	open        bool
	label, text string
}

func (s *Shell) drawWordCaption(c *ui.Context, v *wordDocument) {
	state := &v.insert.caption
	widget.Dialog(c, &widget.DialogSpec{
		Title: "题注", Width: 420, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				wordSelectField(c, "标签", &state.label, wordOptions([]string{"图", "表", "公式"}, nil))
				wordTextField(c, "题注", &state.text)
			}, layout.Pad(16), layout.Gap(8))
		},
		OnOK: func() bool {
			if strings.TrimSpace(state.text) == "" {
				widget.Toast("请输入题注")
				return false
			}
			v.editor.InsertCaption(state.label, state.text)
			s.wordChanged(v)
			return true
		},
	}, &state.open)
}
