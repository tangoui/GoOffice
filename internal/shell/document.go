package shell

import (
	"fmt"
	"image/color"
	"math"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"

	"gooffice/internal/kind"
	"gooffice/internal/workspace"
)

func (s *Shell) drawDocument(c *ui.Context, d *workspace.Doc) {
	if d.Kind == kind.DOC {
		if d.Payload == nil && d.Path == "" {
			d.Payload = newWordDocument()
		}
		if view := s.activeDocument(); view != nil {
			s.drawWordDocument(c, d, view)
			return
		}
	}
	if view := s.activePDF(); view != nil {
		s.drawPDF(c, d, view)
		return
	}
	p := s.palette()
	if d.Kind == kind.XLS {
		s.drawSheet(c, d)
		return
	}
	if d.Kind == kind.PPT {
		s.drawSlide(c, d)
		return
	}
	left, right, paper := s.paperGeometry(c.Size().W, d.Kind)
	w := min(c.Size().W-left-right-40, paper*float32(d.Zoom)/100)
	ui.Row(c, func() {
		if left > 0 {
			ui.Row(c, func() {
				if d.Kind == kind.PDF {
					for _, title := range []string{"缩略图", "目录", "批注"} {
						label(c, title, 12.5, p.Ink3)
					}
				} else {
					label(c, "导航", 11.5, p.Ink3)
				}
			}, layout.W(left), layout.H(36), layout.Gap(18), layout.Pad(12), layout.Shrink(0)).
				Bg(p.Panel)
			ui.Div(c, layout.W(1), layout.Shrink(0)).Bg(p.Line)
		}
		ui.Column(c, func() {
			if d.Kind == kind.DOC && s.flags["ruler"] {
				s.drawRuler(c, w)
			}
			ui.Scroll(c, func() {
				ui.Column(c, func() { s.documentPlaceholder(c, d.Kind) },
					layout.Size(w, w*1.4142), layout.AlignItems(layout.AlignCenter), layout.Center(), layout.Shrink(0)).
					Bg(p.Paper).Shadow(paperShadow())
			}, layout.Grow(1), layout.AlignItems(layout.AlignCenter), layout.Padding(geom.Insets{Top: 24, Left: 20, Right: 20, Bottom: 40}))
		}, layout.Grow(1), layout.MinW(0)).Bg(p.Desk)
		if right > 0 {
			ui.Div(c, layout.W(1), layout.Shrink(0)).Bg(p.Line)
			ui.Column(c, func() {
				title := "属性"
				if d.Kind == kind.DOC {
					title = "批注"
				}
				label(c, title, 11.5, p.Ink3).Layout(layout.Margin(geom.Insets{Top: 10, Left: 12}))
			}, layout.W(right), layout.Shrink(0)).Bg(p.Panel)
		}
	}, layout.Grow(1), layout.MinH(0)).Bg(p.Panel)
}

func (s *Shell) paperGeometry(width float32, k kind.Kind) (left, right, paper float32) {
	left, right, paper = 220, 260, 600
	if width <= 1100 {
		left, right = 200, 0
	}
	if k == kind.DOC {
		paper = 640
		left = 200
		if width > 1100 {
			right = 250
		}
		if !s.flags["docSide"] {
			left = 0
		}
		if !s.flags["docCmt"] {
			right = 0
		}
	} else {
		if !s.flags["pdfSide"] {
			left = 0
		}
		if !s.flags["pdfRight"] {
			right = 0
		}
	}
	return
}

func (s *Shell) fitWidth(d *workspace.Doc) int {
	width := s.lastWidth
	if width == 0 {
		width = 1400
	}
	left, right, paper := s.paperGeometry(width, d.Kind)
	return int(math.Floor(float64((width-left-right-48)/paper*10))) * 10
}

func (s *Shell) drawRuler(c *ui.Context, w float32) {
	p := s.palette()
	ui.Row(c, func() {
		ui.Div(c, layout.Size(w, 18)).Paint(func(l *paint.List, r geom.Rect) {
			for i := range 43 {
				x := r.X + float32(i)*r.W/42
				h := float32(5)
				if i%2 == 0 {
					h = 10
				}
				l.Line(geom.Pt(x, r.Y+r.H-h), geom.Pt(x, r.Y+r.H), 1, p.Ink4)
			}
		})
	}, layout.H(18), layout.Center(), layout.Shrink(0)).Bg(p.Panel)
}

func (s *Shell) drawSheet(c *ui.Context, d *workspace.Doc) {
	p := s.palette()
	head := p.Panel2
	if s.themeName == "dark" || s.themeName == "system" && s.themeDark {
		head = color.NRGBA{R: 0x23, G: 0x27, B: 0x31, A: 255}
	}
	zoom := float32(d.Zoom) / 100
	cw, rh, margin := 104*zoom, 24*zoom, 42*zoom
	ui.Row(c, func() {
		label(c, "A1", 12, p.Ink2).Layout(layout.W(84), layout.Margin(geom.Insets{Left: 10}))
		for _, name := range []string{"x", "check", "fx"} {
			s.symbol(c, name, 14, p.Ink3)
		}
	}, layout.H(34), layout.Middle(), layout.Gap(14)).Bg(p.Panel)
	ui.StackBox(c, func() {
		ui.Div(c, layout.Fill()).Paint(func(l *paint.List, r geom.Rect) {
			l.Fill(geom.R(r.X, r.Y, r.W, rh), geom.Rad(0), head)
			l.Fill(geom.R(r.X, r.Y, margin, r.H), geom.Rad(0), head)
			for x := r.X + margin; x < r.X+r.W; x += cw {
				l.Line(geom.Pt(x, r.Y), geom.Pt(x, r.Y+r.H), 1, p.Line)
			}
			for y := r.Y + rh; y < r.Y+r.H; y += rh {
				l.Line(geom.Pt(r.X, y), geom.Pt(r.X+r.W, y), 1, p.Line)
			}
		})
		ui.Column(c, func() {
			ui.Row(c, func() {
				ui.Div(c, layout.W(margin))
				for i := range int(c.Size().W / cw) {
					ui.Row(c, func() { label(c, string(rune('A'+i)), 11.5, p.Ink3) },
						layout.W(cw), layout.Shrink(0), layout.Center(), layout.Middle())
				}
			}, layout.H(rh))
			ui.Column(c, func() {
				for i := range int(c.Size().H / rh) {
					ui.Row(c, func() { label(c, fmt.Sprint(i+1), 11.5, p.Ink3) },
						layout.Size(margin, rh), layout.Shrink(0), layout.Center(), layout.Middle())
				}
			}, layout.Abs(0, rh, layout.Unset, layout.Unset), layout.W(margin))
			ui.Column(c, func() { s.documentPlaceholder(c, d.Kind) },
				layout.Grow(1), layout.AlignItems(layout.AlignCenter), layout.Center())
		}, layout.Fill())
	}, layout.Grow(1), layout.MinH(0)).Bg(p.Panel).Clip()
	ui.Row(c, func() {
		for _, icon := range []string{"first", "prev", "next", "last"} {
			s.symbol(c, icon, 14, p.Ink3)
		}
		ui.Row(c, func() { label(c, "工作表 1", 12.5, p.XLS) },
			layout.H(29), layout.PadVH(0, 14), layout.Middle()).Bg(p.Panel).
			PaintOver(func(l *paint.List, r geom.Rect) { l.Fill(geom.R(r.X, r.Y+r.H-2, r.W, 2), geom.Rad(0), p.XLS) })
		label(c, "＋", 14, p.Ink3).Layout(layout.Margin(geom.VH(0, 10)))
	}, layout.H(30), layout.Middle(), layout.Gap(6), layout.PadVH(0, 6)).Bg(p.Panel2)
}

func (s *Shell) drawSlide(c *ui.Context, d *workspace.Doc) {
	p := s.palette()
	ui.Row(c, func() {
		ui.Column(c, func() {
			ui.Row(c, func() {
				label(c, "1", 12, p.Ink3)
				ui.Div(c, layout.Size(137, 77)).Bg(p.Paper).Border(2, p.PPT).Radius(3)
			}, layout.Middle(), layout.Gap(9))
		}, layout.W(196), layout.Shrink(0), layout.Pad(12)).Bg(p.Panel)
		ui.Column(c, func() {
			ui.Column(c, func() {
				w := min(c.Size().W-196-44, 800*float32(d.Zoom)/100)
				ui.Column(c, func() { s.documentPlaceholder(c, d.Kind) },
					layout.Size(w, w*.5625), layout.AlignItems(layout.AlignCenter), layout.Center(), layout.Shrink(0)).
					Bg(p.Paper).Shadow(paperShadow())
			}, layout.Grow(1), layout.MinH(0), layout.AlignItems(layout.AlignCenter), layout.Center()).Clip()
			ui.Row(c, func() { label(c, "单击此处添加备注", 13.1, p.Ink3) },
				layout.H(84), layout.Shrink(0), layout.PadVH(8, 16)).Bg(p.Panel)
		}, layout.Grow(1), layout.MinW(0)).Bg(p.Desk)
	}, layout.Grow(1), layout.MinH(0))
}

func (s *Shell) documentPlaceholder(c *ui.Context, k kind.Kind) {
	label(c, k.Label()+"查看与编辑将在 "+stageForKind(k)+" 提供", 14, s.palette().Ink3)
}

func paperShadow() []paint.Shadow {
	return []paint.Shadow{{Y: 1, Blur: 3, Color: color.NRGBA{A: 31}}, {Y: 6, Blur: 18, Spread: -6, Color: color.NRGBA{A: 46}}}
}
