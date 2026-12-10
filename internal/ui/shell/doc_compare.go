package shell

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/workspace"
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
			original, err := v.editor.Document.Snapshot(context.Background())
			if err != nil {
				s.pdfDialogError(err)
				return false
			}
			tab := s.ws.New(kind.DOC)
			tab.Title, tab.Dirty = fmt.Sprintf(i18n.T("word.compare.compare"), filepath.Base(state.path)), true
			result := newWordDocumentFor(docx.CompareDocuments(original, d))
			result.review.sources.original, result.review.sources.revised = newWordDocumentFor(original), newWordDocumentFor(d)
			result.review.sources.original.comparisonPreview = true
			result.review.sources.revised.comparisonPreview = true
			tab.Payload = result
			tab.RibbonTab = "ribbon.tab.review"
			s.flags["docCmt"] = true
			return true
		},
	}, &state.open)
}

type wordComparisonSources struct {
	original, revised *wordDocument
	mode              int
}

func (s *Shell) drawWordComparisonSources(c *ui.Context, tab *workspace.Doc, view *wordDocument, height float32) {
	sources := view.review.sources
	type column struct {
		tab   *workspace.Doc
		view  *wordDocument
		title string
	}
	columns := []column{{tab, view, i18n.T("doc.dropdown.compareResult")}}
	if sources.mode&1 != 0 {
		columns = append(columns, column{
			&workspace.Doc{ID: tab.ID + "-original", Zoom: tab.Zoom}, sources.original, i18n.T("doc.dropdown.compareOriginal"),
		})
	}
	if sources.mode&2 != 0 {
		columns = append(columns, column{
			&workspace.Doc{ID: tab.ID + "-revised", Zoom: tab.Zoom}, sources.revised, i18n.T("doc.dropdown.compareRevised"),
		})
	}
	const titleHeight = 30
	width := max(1, (c.Size().W-float32(len(columns)-1))/float32(len(columns)))
	ui.Row(c, func() {
		for i, col := range columns {
			if i > 0 {
				ui.Div(c, layout.W(1), layout.Shrink(0)).Bg(s.palette().Line)
			}
			ui.Key(c, col.tab.ID, func() {
				ui.Column(c, func() {
					title := ui.Row(c, func() {
						label(c, col.title, 12, s.palette().Ink2).Ellipsis()
					}, layout.Pad(8), layout.H(titleHeight), layout.Middle())
					title.Semantics(a11y.RoleHeading, col.title)
					s.drawWordPages(c, col.tab, col.view, width, max(1, height-titleHeight))
				}, layout.W(width), layout.MinH(0)).Bg(s.palette().Desk).Clip()
			})
		}
	}, layout.Grow(1), layout.MinH(0)).Bg(s.palette().Panel)
}
