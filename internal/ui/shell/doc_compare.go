package shell

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/ui/widget"
)

type wordCompare struct {
	open bool
	path string
}

func (s *Shell) drawWordCompare(c *ui.Context, v *wordDocument) {
	state := &v.review.compare
	widget.Dialog(c, &widget.DialogSpec{
		Title: i18n.T("word.compare.compareDocuments"), Width: 480, Centered: true, OK: i18n.T("ribbon.toolbar.compare"),
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				label(c, i18n.T("word.compare.originalDocument")+s.ws.Active().Title, 13, s.palette().Ink).Ellipsis()
				ui.Row(c, func() {
					name := i18n.T("word.compare.selectTheRevisedWordDocument")
					if state.path != "" {
						name = filepath.Base(state.path)
					}
					label(c, name, 13, s.palette().Ink2).Ellipsis().Layout(layout.Grow(1), layout.MinW(0))
					if ui.Button(c, i18n.T("word.compare.browse")).Clicked() && s.opener != nil {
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
				widget.Toast(i18n.T("word.compare.couldnTCompareDocuments") + err.Error())
				return false
			}
			tab := s.ws.New(kind.DOC)
			tab.Title, tab.Dirty = fmt.Sprintf(i18n.T("word.compare.compare"), filepath.Base(state.path)), true
			result := docx.CompareDocuments(v.editor.Document, d)
			tab.Payload = newWordDocumentFor(result)
			tab.RibbonTab = "ribbon.tab.review"
			s.flags["docCmt"] = true
			return true
		},
	}, &state.open)
}
