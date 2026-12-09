package shell

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"gooffice/internal/core/kind"
	"gooffice/internal/core/ooxml/docx"
	"gooffice/internal/ui/docview"
	wordlayout "gooffice/internal/ui/layout"
	"gooffice/internal/ui/widget"
)

type wordCompare struct {
	open bool
	path string
}

func (s *Shell) drawWordCompare(c *ui.Context, v *wordDocument) {
	state := &v.review.compare
	widget.Dialog(c, &widget.DialogSpec{
		Title: "比较文档", Width: 480, Centered: true, OK: "比较",
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				label(c, "原文档  "+s.ws.Active().Title, 13, s.palette().Ink).Ellipsis()
				ui.Row(c, func() {
					name := "请选择修订后的文字文档"
					if state.path != "" {
						name = filepath.Base(state.path)
					}
					label(c, name, 13, s.palette().Ink2).Ellipsis().Layout(layout.Grow(1), layout.MinW(0))
					if ui.Button(c, "浏览…").Clicked() && s.opener != nil {
						paths, err := s.opener(kind.DOC)
						s.pdfDialogError(err)
						for _, path := range paths {
							if k, _ := kind.FromPath(path); k == kind.DOC {
								state.path = path
								break
							}
						}
					}
				}, layout.Middle(), layout.Gap(8))
			}, layout.Pad(16), layout.Gap(10))
		},
		OnOK: func() bool {
			if state.path == "" {
				return false
			}
			d, err := docx.Open(context.Background(), state.path)
			if err != nil {
				widget.Toast("比较失败：" + err.Error())
				return false
			}
			tab := s.ws.New(kind.DOC)
			tab.Title, tab.Dirty = fmt.Sprintf("比较 - %s", filepath.Base(state.path)), true
			result := docx.CompareDocuments(v.editor.Document, d)
			tab.Payload = &wordDocument{editor: docview.New(result, docShaper{}, wordlayout.Options{Revisions: wordlayout.Markup}),
				review: wordReviewState{mode: wordlayout.Markup}}
			tab.RibbonTab = "审阅"
			s.flags["docCmt"] = true
			return true
		},
	}, &state.open)
}
