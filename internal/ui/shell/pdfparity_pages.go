package shell

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/widget"
)

type pdfPageAdjustments struct {
	operation  string
	open       bool
	choice     string
	title      string
	bookmark   string
	bookmarkOp string
}

func (s *Shell) registerPDFParityPages(add func(command.Command)) {
	for _, item := range []struct {
		action string
		run    func(*pdfDocument)
	}{
		{"importPages", s.insertPDFFile},
		{"replacePages", func(v *pdfDocument) { s.choosePDFPageSource(v, true) }},
		{"importOutline", func(v *pdfDocument) { s.choosePDFPageSource(v, false) }},
		{"reversePages", func(v *pdfDocument) { s.applyPDFPageOp(v, v.Session.ReversePages()) }},
		{"pageSize", func(v *pdfDocument) {
			v.pageAdjust = pdfPageAdjustments{operation: "pageSize", open: true, choice: "a4"}
		}},
		{"splitPage", func(v *pdfDocument) {
			v.pageAdjust = pdfPageAdjustments{operation: "splitPage", open: true, choice: "vertical"}
		}},
		{"outline", func(v *pdfDocument) {
			v.pageAdjust = pdfPageAdjustments{operation: "outline", open: true, bookmarkOp: "add"}
		}},
		{"deskew", func(v *pdfDocument) {
			v.pageAdjust = pdfPageAdjustments{operation: "deskew", open: true}
		}},
	} {
		add(command.Command{ID: "pd:parity:" + item.action, Label: i18n.T("pdf.parity." + item.action),
			Enabled: func() bool {
				return s.pdfEditable() && (item.action != "reversePages" || len(s.activePDF().Sizes) > 1)
			},
			Run: func(string) { item.run(s.activePDF()) },
		})
	}
}

func (s *Shell) choosePDFPageSource(v *pdfDocument, replace bool) {
	if s.opener == nil {
		return
	}
	sources, err := s.opener(kind.PDF)
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	if len(sources) == 0 {
		return
	}
	if replace {
		err = v.Session.ReplacePages(v.SelectedPages(), sources[0])
	} else {
		err = v.Session.ImportBookmarks(sources[0])
	}
	s.applyPDFPageOp(v, err)
}

func (s *Shell) drawPDFPageAdjustments(c *ui.Context, v *pdfDocument) {
	d := &v.pageAdjust
	if !d.open {
		return
	}
	title := i18n.T("pdf.parity." + d.operation)
	widget.Dialog(c, &widget.DialogSpec{Title: title, Width: 430, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				switch d.operation {
				case "pageSize":
					ui.Select(c, &d.choice, []ui.Option{{Value: "a4", Label: "A4"}, {Value: "a3", Label: "A3"}, {Value: "letter", Label: "Letter"}}).A11yLabel(title)
				case "splitPage":
					ui.RadioGroup(c, &d.choice, []ui.Option{{Value: "vertical", Label: i18n.T("pdf.parity.splitLeftRight")},
						{Value: "horizontal", Label: i18n.T("pdf.parity.splitTopBottom")}})
				case "deskew":
					angle := i18n.T("pdf.parity.deskewAngle")
					ui.Input(c, &d.choice).A11yLabel(angle).Placeholder(angle)
				case "outline":
					s.drawPDFBookmarkFields(c, v, d)
				}
			}, layout.Pad(16), layout.Gap(8))
		}, OnOK: func() bool {
			var err error
			switch d.operation {
			case "pageSize":
				size := map[string][2]float64{"a4": {595.28, 841.89}, "a3": {841.89, 1190.55}, "letter": {612, 792}}[d.choice]
				err = v.Session.ResizePages(v.SelectedPages(), size[0], size[1])
			case "splitPage":
				err = v.Session.SplitPage(v.Current+1, d.choice == "vertical")
			case "deskew":
				angle, parseErr := strconv.ParseFloat(strings.TrimSpace(d.choice), 64)
				if parseErr != nil || math.IsNaN(angle) || math.Abs(angle) > 15 || angle == 0 {
					widget.Toast(i18n.T("pdf.parity.deskewAngle"))
					return false
				}
				pages := v.SelectedPages()
				for i := range pages {
					pages[i]--
				}
				return s.runPDFRewrite(v, title, false, func(ctx context.Context, doc engine.Doc) ([]byte, error) {
					return engine.DeskewPages(ctx, doc, pages, angle)
				})
			case "outline":
				err = editPDFBookmark(v, d)
			}
			s.applyPDFPageOp(v, err)
			return err == nil
		}}, &d.open)
}

func (s *Shell) drawPDFBookmarkFields(c *ui.Context, v *pdfDocument, d *pdfPageAdjustments) {
	choices := []ui.Option{{Value: "add", Label: i18n.T("pdf.parity.addBookmark")}}
	if len(v.Outline) != 0 {
		choices = append(choices, ui.Option{Value: "rename", Label: i18n.T("pdf.parity.renameBookmark")},
			ui.Option{Value: "delete", Label: i18n.T("pdf.parity.deleteBookmark")})
	}
	ui.RadioGroup(c, &d.bookmarkOp, choices)
	if d.bookmarkOp != "add" {
		options := make([]ui.Option, len(v.Outline))
		for i, bookmark := range v.Outline {
			options[i] = ui.Option{Value: strconv.Itoa(i), Label: fmt.Sprintf("%d. %s", i+1, bookmark.Title)}
		}
		ui.Select(c, &d.bookmark, options).A11yLabel(i18n.T("pdf.parity.outline"))
	}
	if d.bookmarkOp != "delete" {
		ui.Input(c, &d.title).A11yLabel(i18n.T("pdf.parity.bookmarkTitle")).Placeholder(i18n.T("pdf.parity.bookmarkTitle"))
	}
}

func editPDFBookmark(v *pdfDocument, d *pdfPageAdjustments) error {
	title := strings.TrimSpace(d.title)
	if d.bookmarkOp != "delete" && title == "" {
		return i18n.Error("pdf.parity.bookmarkTitle")
	}
	return v.Session.EditBookmarks(func(items []pdfcpu.Bookmark) ([]pdfcpu.Bookmark, error) {
		if d.bookmarkOp == "add" {
			items = append(items, pdfcpu.Bookmark{Title: title, PageFrom: v.Current + 1})
			slices.SortStableFunc(items, func(a, b pdfcpu.Bookmark) int { return cmp.Compare(a.PageFrom, b.PageFrom) })
			return items, nil
		}
		index, err := strconv.Atoi(d.bookmark)
		if err != nil || index < 0 || index >= len(items) {
			return nil, i18n.Error("pdf.parity.selectBookmark")
		}
		if d.bookmarkOp == "delete" {
			return slices.Delete(items, index, index+1), nil
		}
		items[index].Title = title
		return items, nil
	})
}
