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

func (s *Shell) drawWordReference(c *ui.Context, v *wordDocument) {
	state := &v.insert.reference
	widget.Dialog(c, &widget.DialogSpec{
		Title: "交叉引用", Width: 440, Centered: true,
		Body: func(c *ui.Context, _ int) {
			titles, ids := []string{}, []string{}
			for _, caption := range v.editor.Document.Captions() {
				titles, ids = append(titles, caption.Text), append(ids, caption.Bookmark)
			}
			ui.Column(c, func() {
				if len(ids) == 0 {
					ui.Text(c, "请先插入题注")
				} else {
					wordSelectField(c, "引用题注", &state.text, wordOptions(ids, titles))
				}
			}, layout.Pad(16))
		},
		OnOK: func() bool {
			ref := v.editor.Document.CrossReference(state.text)
			if ref == nil {
				return false
			}
			v.editor.InsertInline(ref)
			s.wordChanged(v)
			return true
		},
	}, &state.open)
}
