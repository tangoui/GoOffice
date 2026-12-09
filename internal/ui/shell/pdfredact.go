package shell

import (
	"context"
	"fmt"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"

	"gooffice/internal/core/pdf/engine"
	"gooffice/internal/ui/command"
	"gooffice/internal/ui/widget"
)

type pdfRedactView struct {
	query               engine.RedactQuery
	findOpen, applyOpen bool
	focus               bool
	count               int
}

func (s *Shell) registerPDFRedaction(add func(command.Command)) {
	enabled := func() bool { return s.activePDF() != nil }
	add(command.Command{ID: "pd:redact", Label: "密文", Enabled: enabled, Run: func(string) {
		s.setPDFTool(s.activePDF(), "redact")
	}})
	add(command.Command{ID: "pd:rdfind", Label: "查找并标记密文", Enabled: enabled, Run: func(string) {
		s.openPDFFindRedaction(s.activePDF())
	}})
	add(command.Command{ID: "pd:rdapply", Label: "应用全部密文", Enabled: enabled, Run: func(string) {
		s.confirmPDFRedactions(s.activePDF())
	}})
}

func (s *Shell) openPDFRedactionMenu(c *ui.Context, r geom.Rect, title string) bool {
	v := s.activePDF()
	if v == nil || title != "密文" {
		return false
	}
	widget.OpenMenu(c, title, []widget.MenuItem{
		{Label: "标记区域", Icon: "crop", Run: func() { s.setPDFTool(v, "redact") }},
		{Label: "查找并涂黑…", Icon: "find", Run: func() { s.openPDFFindRedaction(v) }},
		{Separator: true},
		{Label: "应用全部密文", Icon: "check", Disabled: len(s.pdfRedactionRegions(v)) == 0, Run: func() { s.confirmPDFRedactions(v) }},
	}, geom.Pt(r.X, r.Bottom()+3))
	return true
}

func (s *Shell) openPDFFindRedaction(v *pdfDocument) {
	v.redact.query = engine.RedactQuery{Phone: true}
	v.redact.findOpen, v.redact.focus = true, true
}

func (s *Shell) pdfRedactionRegions(v *pdfDocument) map[int][]engine.Rect {
	s.loadPDFAnnots(v)
	regions := make(map[int][]engine.Rect)
	for _, a := range v.annotations {
		if a.Type == "redact" {
			rects := a.QuadRects
			if len(rects) == 0 {
				rects = []engine.Rect{a.Rect}
			}
			regions[a.page] = append(regions[a.page], rects...)
		}
	}
	return regions
}

func (s *Shell) confirmPDFRedactions(v *pdfDocument) {
	v.redact.count = 0
	s.loadPDFAnnots(v)
	for _, a := range v.annotations {
		if a.Type == "redact" {
			v.redact.count++
		}
	}
	if v.redact.count == 0 {
		widget.Toast("没有待应用的密文区域")
		return
	}
	v.redact.applyOpen = true
}

func (s *Shell) drawPDFRedactionDialogs(c *ui.Context, v *pdfDocument) {
	if !v.redact.findOpen && !v.redact.applyOpen {
		return
	}
	ui.ConfigProvider(c).PrimaryColor(s.palette().PDF).Body(func() {
		s.drawPDFRedactionDialogContents(c, v)
	})
}

func (s *Shell) drawPDFRedactionDialogContents(c *ui.Context, v *pdfDocument) {
	d, p := &v.redact, s.palette()
	widget.Dialog(c, &widget.DialogSpec{Title: "查找并标记密文", Width: 420, Centered: true, OK: "全部涂黑",
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				ui.Row(c, func() {
					label(c, "查找", 13, p.Ink2).Layout(layout.W(94))
					field := ui.Input(c, &d.query.Keyword).A11yLabel("查找").Placeholder("例如：手机号、身份证号或关键词").Layout(layout.Grow(1), layout.H(30))
					if box, ok := c.RectOf(field.ID()); d.focus && ok && box.W > 0 {
						field.Focus()
						d.focus = false
					}
				}, layout.Middle())
				ui.Column(c, func() {
					ui.Checkbox(c, "同时匹配手机号（11 位数字）", &d.query.Phone)
					ui.Checkbox(c, "同时匹配金额（数字 + 万元/亿元）", &d.query.Amount)
				})
			}, layout.Pad(16), layout.Gap(8))
		}, OnOK: func() bool {
			return s.markPDFRedactionMatches(v, d.query)
		}}, &d.findOpen)
	widget.Dialog(c, &widget.DialogSpec{Title: "应用密文", Width: 400, Centered: true, OK: "应用",
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				ui.Text(c, fmt.Sprintf("将永久删除 %d 处标记区域下的文字和图像，保存后无法恢复。继续吗？", d.count)).Size(13.5).Color(p.Ink2).LineHeight(22)
			}, layout.Pad(16))
		}, OnOK: func() bool {
			if err := v.Session.ApplyRedactions(context.Background(), s.pdfRedactionRegions(v)); err != nil {
				widget.Toast("应用密文失败：" + err.Error())
				return false
			}
			s.applyPDFPageOp(v, nil)
			s.loadPDFAnnots(v)
			widget.Toast(fmt.Sprintf("已应用 %d 处密文", d.count))
			return true
		}}, &d.applyOpen)
}

func (s *Shell) markPDFRedactionMatches(v *pdfDocument, query engine.RedactQuery) bool {
	ctx := context.Background()
	var matches []engine.Hit
	if err := v.Session.WithDoc(func(doc engine.Doc) error {
		var err error
		matches, err = engine.FindRedactions(ctx, doc.PageCount(), doc.Text, query)
		return err
	}); err != nil {
		widget.Toast("查找密文失败：" + err.Error())
		return false
	}
	if len(matches) == 0 {
		widget.Toast("没有找到匹配的内容")
		return true
	}
	for _, hit := range matches {
		for _, r := range hit.Rects {
			a := engine.Annot{Type: "redact", Rect: r, Author: "我", Color: defaultPDFInk, Width: 2, Opacity: 1}
			if _, err := v.Session.AddAnnot(ctx, hit.Page, a); err != nil {
				s.refreshPDFAnnots(v)
				widget.Toast("标记密文失败：" + err.Error())
				return false
			}
		}
	}
	s.refreshPDFAnnots(v)
	widget.Toast(fmt.Sprintf("已标记 %d 处", len(matches)))
	return true
}

func (s *Shell) drawPDFRedactionProperties(c *ui.Context, v *pdfDocument, a pdfAnnotation, width float32) {
	p := s.palette()
	ui.Column(c, func() {
		label(c, "密文", 11.5, p.Ink3)
		ui.Paragraph(c, "已标记，尚未应用。应用后无法恢复下面的内容（保存前仍可撤销）。").Size(12).Color(p.Ink2)
		if ui.Button(c, "应用全部密文").Clicked() {
			s.confirmPDFRedactions(v)
		}
		ui.Row(c, func() {
			if ui.Button(c, "删除").Danger().Clicked() {
				s.deletePDFAnnot(v, a.ID)
			}
			ui.Div(c, layout.Grow(1))
			if ui.Button(c, "完成").Clicked() {
				v.SelectedAnnot = ""
				c.Invalidate()
			}
		}, layout.Gap(8), layout.Middle())
	}, layout.W(width), layout.Shrink(0), layout.PadVH(10, 12), layout.Gap(8)).Bg(p.Panel)
}
