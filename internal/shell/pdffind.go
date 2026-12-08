package shell

import (
	"context"
	"fmt"
	"image/color"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"

	"gooffice/internal/pdf/engine"
	"gooffice/internal/pdfview"
	"gooffice/internal/widget"
)

func (s *Shell) findPDF(v *pdfDocument, query string) {
	if v.findCancel != nil {
		v.findCancel()
	}
	v.Query, v.Hits, v.Hit, v.findResultsQuery = query, nil, 0, ""
	query = strings.TrimSpace(query)
	if query == "" {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	v.findCancel = cancel
	post := s.pdf.post
	work := func() {
		var hits []engine.Hit
		err := v.Session.WithDoc(func(doc engine.Doc) error {
			var err error
			hits, err = doc.Search(ctx, query, engine.SearchOpt{MatchCase: true})
			return err
		})
		complete := func() {
			if ctx.Err() != nil || v.closed {
				return
			}
			if err != nil {
				widget.Toast("查找失败：" + err.Error())
				return
			}
			v.Hits, v.Hit, v.findResultsQuery = hits, 0, query
			v.StepHit(0)
		}
		if post == nil {
			complete()
		} else {
			post(complete)
		}
	}
	if post == nil {
		work()
	} else {
		go work()
	}
}

func (s *Shell) closePDFFind(v *pdfDocument) {
	v.FindOpen = false
	s.findPDF(v, "")
}

func (s *Shell) drawPDFFind(c *ui.Context, v *pdfDocument, width float32) {
	p := s.palette()
	ui.Key(c, "pdf-find", func() {
		ui.Row(c, func() {
			s.symbol(c, "find", 14, p.Ink3)
			query := v.Query
			field := ui.Input(c, &query).A11yLabel("在文档中查找").Placeholder("在文档中查找").Borderless().Width(min(150, width/3))
			if v.findFocus {
				field.Focus().SelectAll()
				v.findFocus = false
			}
			if field.Changed() {
				s.findPDF(v, query)
			}
			for _, e := range c.KeysFor(field.ID()) {
				if e.Down && e.Key == input.KeyEnter {
					step := 1
					if e.Mods.Has(input.ModShift) {
						step = -1
					}
					v.StepHit(step)
					c.Invalidate()
				}
			}
			status := ""
			if len(v.Hits) > 0 {
				status = fmt.Sprintf("第 %d / %d 处", v.Hit+1, len(v.Hits))
			} else if v.findResultsQuery != "" {
				status = "没有结果"
			}
			label(c, status, 11.8, p.Ink3).NoWrap().Layout(layout.MinW(52))
			for i, item := range [][2]string{{"上一个", "up"}, {"下一个", "down"}, {"关闭查找", "x"}} {
				box := ui.Row(c, func() { s.symbol(c, item[1], 14, p.Ink2) }, layout.Size(24, 26), layout.Center(), layout.Middle()).Radius(5)
				if buttonHit(c, box, item[0], i < 2 && len(v.Hits) == 0, p.Hover).Clicked {
					if i == 2 {
						s.closePDFFind(v)
					} else {
						v.StepHit(2*i - 1)
					}
					c.Invalidate()
				}
			}
		}, layout.Abs(layout.Unset, 10, 18, layout.Unset), layout.Gap(2), layout.Middle(), layout.PadSE(4, 4, 10)).Bg(p.Panel).Border(1, p.Line).Radius(8).Shadow(paperShadow())
	})
}

func (s *Shell) pdfPageText(v *pdfDocument, page int) engine.PageText {
	if p, ok := v.pageTexts[page]; ok {
		return p
	}
	var p engine.PageText
	err := v.Session.WithDoc(func(doc engine.Doc) error {
		var err error
		p, err = doc.Text(context.Background(), page)
		return err
	})
	if err == nil {
		if len(v.pageTexts) > 12 {
			clear(v.pageTexts)
		}
		if v.pageTexts == nil {
			v.pageTexts = make(map[int]engine.PageText)
		}
		v.pageTexts[page] = p
	}
	return p
}

func (s *Shell) interactPDFText(c *ui.Context, v *pdfDocument, pb pdfview.PageBox, box *ui.Box) {
	if v.Reading {
		return
	}
	r := box.Rect()
	box.Interact(input.CursorText)
	for _, e := range c.PointerEvents() {
		switch e.Kind {
		case input.Press:
			if e.Button != input.ButtonLeft || !r.Contains(e.Pos) || widget.MenuOpen(c) {
				continue
			}
			v.selecting, v.selectPage = true, pb.Index
			v.selectStart = pb.DisplayPoint(e.Pos.X-r.X, e.Pos.Y-r.Y)
			v.Selection = pdfview.TextSelection{}
			c.Invalidate()
		case input.Move, input.Release:
			if !v.selecting || v.selectPage != pb.Index {
				continue
			}
			to := pb.DisplayPoint(e.Pos.X-r.X, e.Pos.Y-r.Y)
			if to != v.selectStart {
				v.SelectText(pb.Index, s.pdfPageText(v, pb.Index), v.selectStart, to)
			}
			if e.Kind == input.Release {
				v.selecting = false
			}
			c.Invalidate()
		}
	}
	if pos, ok := c.ContextMenuFor(box.ID()); ok {
		widget.OpenMenu(c, "PDF 页面", []widget.MenuItem{
			{Label: "复制文字", Icon: "copy", Shortcut: "⌘C", Disabled: v.Selection.Text == "", Run: func() { copyPDFSelection(v, c.Window().WriteClipboard) }},
			{Label: "高亮所选文字", Icon: "hl", Disabled: v.Selection.Text == "", Stage: "M1"},
			{Separator: true}, {Label: "向右旋转 90°", Icon: "rotate", Run: func() { s.applyPDFPageOp(v, v.Session.Rotate([]int{pb.Index + 1}, 90)) }},
		}, pos)
	}
}

func (s *Shell) paintPDFText(l *paint.List, v *pdfDocument, pb pdfview.PageBox, rect geom.Rect) {
	for i, hit := range v.Hits {
		if hit.Page != pb.Index {
			continue
		}
		col := color.NRGBA{R: 255, G: 214, A: 95}
		if i == v.Hit {
			col = color.NRGBA{R: 255, G: 152, A: 132}
		}
		for _, box := range hit.Rects {
			l.Fill(pb.DisplayRect(rect, box), geom.Rad(2), col)
		}
	}
	if v.Selection.Page == pb.Index {
		for _, box := range v.Selection.Rects {
			l.Fill(pb.DisplayRect(rect, box), geom.Rad(1), color.NRGBA{R: 64, G: 115, B: 246, A: 70})
		}
	}
}

func copyPDFSelection(v *pdfDocument, write func(string)) {
	if v.Selection.Text != "" {
		write(v.Selection.Text)
		widget.Toast("已复制")
	}
}
