package shell

import (
	"path/filepath"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"gooffice/internal/core/textformat"
	"gooffice/internal/core/workspace"
	"gooffice/internal/ui/widget"
)

type wordTextSave struct {
	open, closeAfter bool
	doc              *workspace.Doc
	path, encoding   string
}

func (s *Shell) drawWordTextSave(c *ui.Context) {
	state := &s.docSave.text
	if !state.open {
		return
	}
	widget.Dialog(c, &widget.DialogSpec{Title: "另存为纯文本", Width: 420, OK: "保存",
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				p := s.palette()
				label(c, filepath.Base(state.path), 13, p.Ink2)
				label(c, "文本编码", 13, p.Ink)
				ui.Select(c, &state.encoding, ui.Opts(string(textformat.UTF8), string(textformat.UTF16LE), string(textformat.UTF16BE),
					string(textformat.GB18030), string(textformat.Big5), string(textformat.ShiftJIS))).A11yLabel("文本编码").Layout(layout.W(210))
				label(c, "纯文本仅保留文字内容。", 12, p.Ink3)
			}, layout.Pad(16), layout.Gap(10))
		}, OnOK: func() bool {
			doc := state.doc
			if s.ws.FindPath(state.path) != nil && s.ws.FindPath(state.path) != doc {
				widget.Toast("该文件已在其他标签中打开")
				return false
			}
			v, _ := doc.Payload.(*wordDocument)
			if v == nil || v.editor == nil {
				return true
			}
			return s.finishWordSave(doc, v, state.path, textformat.Encoding(state.encoding), state.closeAfter)
		},
	}, &state.open)
	if !state.open {
		*state = wordTextSave{}
	}
}
