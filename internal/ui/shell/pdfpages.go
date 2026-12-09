package shell

import (
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"gooffice/internal/core/kind"
	"gooffice/internal/ui/command"
	"gooffice/internal/ui/widget"
)

type pdfPagesDialog struct {
	deleteOpen, extractOpen bool
	pages                   []int
	rangeText               string
	remove, separate        bool
}

func parsePDFRange(input string, count int) []int {
	var pages []int
	seen := make(map[int]bool)
	for _, part := range strings.FieldsFunc(input, func(r rune) bool { return unicode.IsSpace(r) || r == ',' || r == '，' }) {
		start, end, hasRange := strings.Cut(part, "-")
		a, err := strconv.Atoi(start)
		if err != nil || !decimalDigits(start) {
			continue
		}
		b := a
		if hasRange {
			b, err = strconv.Atoi(end)
			if err != nil || !decimalDigits(end) {
				continue
			}
		}
		for page := max(1, min(a, b)); page <= min(count, max(a, b)); page++ {
			if !seen[page] {
				seen[page] = true
				pages = append(pages, page)
			}
		}
	}
	slices.Sort(pages)
	return pages
}

func decimalDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func (s *Shell) registerPDFPages(add func(command.Command)) {
	for _, entry := range []struct {
		id, title string
		run       func(*pdfDocument)
	}{
		{"blank", "插入空白页", s.insertPDFBlank}, {"del", "删除页面", s.confirmPDFDelete}, {"extract", "提取页面", s.openPDFExtract},
		{"rotr", "向右旋转", func(v *pdfDocument) { s.rotatePDFPages(v, 90) }}, {"rotl", "向左旋转", func(v *pdfDocument) { s.rotatePDFPages(v, -90) }},
		{"up", "上移", func(v *pdfDocument) { s.shiftPDFPages(v, -1) }}, {"down", "下移", func(v *pdfDocument) { s.shiftPDFPages(v, 1) }},
		{"dup", "复制页面", s.duplicatePDFPages},
	} {
		add(command.Command{ID: "pd:pg:" + entry.id, Label: entry.title, Enabled: func() bool { return s.activePDF() != nil }, Run: func(string) { entry.run(s.activePDF()) }})
	}
}

func (s *Shell) travelPDF(v *pdfDocument, redo bool) {
	work, message := v.Session.Undo, "没有可以撤销的操作"
	if redo {
		work, message = v.Session.Redo, "没有可以恢复的操作"
	}
	if !work() {
		widget.Toast(message)
		return
	}
	s.applyPDFPageOp(v, nil)
}

func (s *Shell) confirmPDFDelete(v *pdfDocument) {
	pages := v.SelectedPages()
	if len(pages) >= len(v.Sizes) {
		widget.Toast("不能删除全部页面")
		return
	}
	v.pagesDialog.pages, v.pagesDialog.deleteOpen = pages, true
}

func (s *Shell) openPDFExtract(v *pdfDocument) {
	pages := v.SelectedPages()
	parts := make([]string, len(pages))
	for i, p := range pages {
		parts[i] = strconv.Itoa(p)
	}
	v.pagesDialog = pdfPagesDialog{extractOpen: true, rangeText: strings.Join(parts, ",")}
}

func (s *Shell) drawPDFPageDialogs(c *ui.Context, v *pdfDocument) {
	d := &v.pagesDialog
	if d.deleteOpen {
		what := fmt.Sprintf("%d 页", len(d.pages))
		if len(d.pages) == 1 {
			what = fmt.Sprintf("第 %d 页", d.pages[0])
		}
		widget.Dialog(c, &widget.DialogSpec{Title: "删除页面", Width: 420, Centered: true, OK: "删除",
			Body: func(c *ui.Context, _ int) {
				label(c, "删除 "+what+"？可以用撤销恢复。", 13, s.palette().Ink).Layout(layout.Pad(16))
			},
			OnOK: func() bool { s.applyPDFPageOp(v, v.Session.DeletePages(d.pages)); return true }}, &d.deleteOpen)
	}
	if d.extractOpen {
		widget.Dialog(c, &widget.DialogSpec{Title: "提取页面", Width: 420, OK: "提取", Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				ui.Row(c, func() {
					label(c, "页面范围", 13, s.palette().Ink2).Layout(layout.W(75))
					ui.Input(c, &d.rangeText).A11yLabel("页面范围").Layout(layout.Grow(1))
				}, layout.Middle())
				label(c, fmt.Sprintf("例如 1,3-5，共 %d 页", len(v.Sizes)), 12, s.palette().Ink3)
				ui.Checkbox(c, "提取后从原文件删除这些页", &d.remove)
				ui.Checkbox(c, "每页单独存成一个文件", &d.separate)
			}, layout.Pad(16), layout.Gap(8))
		}, OnOK: func() bool {
			pages := parsePDFRange(d.rangeText, len(v.Sizes))
			if len(pages) == 0 {
				widget.Toast("页面范围不对")
				return false
			}
			if d.remove && len(pages) == len(v.Sizes) {
				widget.Toast("不能删除全部页面")
				return false
			}
			if s.pdf.output == nil {
				return false
			}
			path := s.ws.Active().Path
			name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)) + "（提取）.pdf"
			out, err := s.pdf.output("提取页面", name, d.separate)
			if err != nil {
				s.pdfDialogError(err)
				return false
			}
			if samePDFPath(out, path) {
				widget.Toast("请选择其他保存位置")
				return false
			}
			if err := v.Session.Extract(pages, out, d.separate); err != nil {
				widget.Toast(err.Error())
				return false
			}
			if d.remove {
				s.applyPDFPageOp(v, v.Session.DeletePages(pages))
			}
			widget.Toast(fmt.Sprintf("已提取 %d 页", len(pages)))
			return true
		}}, &d.extractOpen)
	}
}

func samePDFPath(x, y string) bool {
	a, errA := filepath.Abs(x)
	b, errB := filepath.Abs(y)
	return errA == nil && errB == nil && a == b
}

func (s *Shell) shiftPDFPages(v *pdfDocument, direction int) {
	pages := v.SelectedPages()
	before := max(1, pages[0]-1)
	if direction > 0 {
		before = min(len(v.Sizes)+1, pages[len(pages)-1]+2)
	}
	s.applyPDFPageOp(v, v.Session.Move(pages, before))
}

func (s *Shell) duplicatePDFPages(v *pdfDocument) {
	pages := v.SelectedPages()
	s.applyPDFPageOp(v, v.Session.Duplicate(pages))
}

func (s *Shell) pdfPageRibbonMenu(v *pdfDocument, title string) []widget.MenuItem {
	if title == "旋转" {
		return []widget.MenuItem{{Label: "向右旋转 90°", Icon: "rotate", Run: func() { s.rotatePDFPages(v, 90) }},
			{Label: "向左旋转 90°", Run: func() { s.rotatePDFPages(v, -90) }}, {Separator: true},
			{Label: "旋转全部页面", Run: func() {
				pages := make([]int, len(v.Sizes))
				for i := range pages {
					pages[i] = i + 1
				}
				s.applyPDFPageOp(v, v.Session.Rotate(pages, 90))
			}},
		}
	}
	return []widget.MenuItem{{Label: "空白页", Icon: "inspage", Run: func() { s.insertPDFBlank(v) }},
		{Label: "复制当前页", Icon: "dup", Run: func() { s.duplicatePDFPages(v) }},
		{Label: "从文件插入…", Icon: "open", Run: func() { s.insertPDFFile(v) }},
		{Label: "从扫描仪…", Stage: "M5"},
	}
}

func (s *Shell) insertPDFFile(v *pdfDocument) {
	if s.opener == nil {
		return
	}
	paths, err := s.opener(kind.PDF)
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	if len(paths) == 0 {
		return
	}
	pages := v.SelectedPages()
	s.applyPDFPageOp(v, v.Session.InsertFiles(pages[len(pages)-1], paths))
}
