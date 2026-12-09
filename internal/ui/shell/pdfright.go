package shell

import (
	"context"
	"fmt"
	"image/color"
	"strconv"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"

	"gooffice/internal/core/pdf/engine"
	"gooffice/internal/ui/widget"
)

var pdfInkColors = []color.NRGBA{
	defaultPDFInk, {R: 43, G: 108, B: 240, A: 255}, {R: 31, G: 157, B: 85, A: 255},
	{R: 255, G: 138, A: 255}, {R: 17, G: 24, B: 39, A: 255}, {R: 139, G: 92, B: 246, A: 255},
}
var pdfInkNames = []string{"红", "蓝", "绿", "橙", "黑", "紫"}
var pdfHighlightColors = []color.NRGBA{{R: 255, G: 214, A: 107}, {G: 180, B: 42, A: 56}, {R: 93, G: 135, B: 255, A: 71}, {R: 245, G: 63, B: 140, A: 64}, {R: 255, G: 125, A: 77}}
var pdfHighlightNames = []string{"黄", "绿", "蓝", "粉", "橙"}
var pdfFillColors = []color.NRGBA{{}, {R: 255, G: 214, A: 64}, {R: 93, G: 135, B: 255, A: 46}, {R: 229, G: 72, B: 77, A: 38}}

func (s *Shell) drawPDFProperties(c *ui.Context, v *pdfDocument, width float32) {
	for _, a := range v.annotations {
		if a.ID == v.SelectedAnnot {
			s.drawPDFAnnotProperties(c, v, a, width)
			return
		}
	}
	s.drawPDFInfo(c, v, width)
}

func (s *Shell) pdfColorChoices(c *ui.Context, colors []color.NRGBA, names []string, selected color.NRGBA, apply func(color.NRGBA)) {
	p := s.palette()
	for i, col := range colors {
		box := ui.Div(c, layout.Size(20, 20)).Bg(col).Radius(10).Border(2, p.Panel)
		if col == selected {
			box.Border(2, p.Accent)
		}
		if buttonHit(c, box, names[i], false, col).Clicked {
			apply(col)
			c.Invalidate()
		}
	}
}

func (s *Shell) drawPDFAnnotProperties(c *ui.Context, v *pdfDocument, a pdfAnnotation, width float32) {
	if a.Type == "redact" {
		s.drawPDFRedactionProperties(c, v, a, width)
		return
	}
	p := s.palette()
	ui.Div(c, layout.W(1), layout.Shrink(0)).Bg(p.Line)
	ui.Key(c, a.ID, func() {
		ui.Scroll(c, func() {
			ui.Row(c, func() {
				label(c, pdfAnnotLabels[a.Type], 11.5, p.Ink3)
				if a.Resolved {
					label(c, "已完成", 10, p.OK)
				}
			}, layout.Gap(6))
			ui.Column(c, func() {
				if a.Type != "image" && a.Type != "link" {
					colors, names := pdfInkColors, pdfInkNames
					if a.Type == "highlight" {
						colors, names = pdfHighlightColors, pdfHighlightNames
					}
					ui.Row(c, func() {
						label(c, "颜色", 12, p.Ink2).Layout(layout.W(49))
						s.pdfColorChoices(c, colors, names, a.Color, func(col color.NRGBA) { a.Color = col; s.updatePDFAnnot(v, a) })
					}, layout.Gap(6), layout.Middle())
				}
				opacity := a.Opacity * 100
				s.pdfPropertySlider(c, "不透明度", &opacity, 20, 100, 5, fmt.Sprintf("%.0f%%", opacity), func() { a.Opacity = opacity / 100; s.updatePDFAnnot(v, a) })
				switch a.Type {
				case "ink", "rect", "ellipse", "line", "arrow":
					stroke := a.Width
					s.pdfPropertySlider(c, "粗细", &stroke, 1, 10, 1, fmt.Sprintf("%.0f 磅", stroke), func() { a.Width = stroke; s.updatePDFAnnot(v, a) })
				}
				if a.Type == "rect" || a.Type == "ellipse" {
					value := "0"
					for i, col := range pdfFillColors {
						if col == a.Fill {
							value = strconv.Itoa(i)
						}
					}
					s.pdfPropertySelect(c, "填充", &value, []ui.Option{{Value: "0", Label: "无填充"}, {Value: "1", Label: "浅黄"}, {Value: "2", Label: "浅蓝"}, {Value: "3", Label: "浅红"}}, func() { i, _ := strconv.Atoi(value); a.Fill = pdfFillColors[i]; s.updatePDFAnnot(v, a) })
				}
				if a.Type == "text" {
					value := fmt.Sprintf("%.0f", a.FontSize)
					if a.FontSize == 0 {
						value = "10"
					}
					s.pdfPropertySelect(c, "字号", &value, []ui.Option{{Value: "10", Label: "小"}, {Value: "12", Label: "中"}, {Value: "17", Label: "大"}, {Value: "24", Label: "特大"}}, func() { a.FontSize, _ = strconv.ParseFloat(value, 64); s.updatePDFAnnot(v, a) })
				}
				if a.Type == "link" && ui.Button(c, "修改链接…").Clicked() {
					s.editPDFAnnot(v, a, "link")
					c.Invalidate()
				}
				ui.Row(c, func() { label(c, "作者", 12, p.Ink3); label(c, a.Author, 12, p.Ink2) }, layout.Gap(18), layout.Middle())
				if a.Type != "note" && a.Contents != "" {
					ui.Column(c, func() { label(c, "“"+a.Contents+"”", 12, p.Ink2) }, layout.Pad(8)).Bg(p.Panel2).Radius(6)
				}
				pdfDeskTitle(c, "评论", p)
				comment := a.Comment
				if a.Type == "note" {
					comment = a.Contents
				}
				field := ui.TextArea(c, &comment).A11yLabel("评论").Placeholder("写点什么…").Rows(3)
				v.annotationFieldFocused = field.Focused()
				if field.Changed() {
					if a.Type == "note" {
						a.Contents = comment
					} else {
						a.Comment = comment
					}
					s.updatePDFAnnot(v, a)
				}
				for _, reply := range a.Replies {
					ui.Column(c, func() {
						label(c, reply.Author, 12, p.Ink).Strong()
						ui.Text(c, reply.Text).Size(12).Color(p.Ink2)
						if !reply.Modified.IsZero() {
							label(c, reply.Modified.Local().Format("2006-01-02 15:04"), 10.5, p.Ink3)
						}
					}, layout.Gap(3), layout.Pad(8)).Bg(p.Panel2).Radius(6)
				}
				draft := ui.State(c, pdfReplyDraftID, func() string { return "" })
				reply := ui.Input(c, draft).A11yLabel("答复").Placeholder("答复…（回车发送）")
				v.annotationFieldFocused = v.annotationFieldFocused || reply.Focused()
				if reply.Submitted() && strings.TrimSpace(*draft) != "" {
					s.addPDFReply(v, a, strings.TrimSpace(*draft))
					*draft = ""
				}
				ui.Row(c, func() {
					if ui.Button(c, "删除").Danger().Clicked() {
						s.deletePDFAnnot(v, a.ID)
					}
					status := "标为完成"
					if a.Resolved {
						status = "重新打开"
					}
					if ui.Button(c, status).Clicked() {
						a.Resolved = !a.Resolved
						s.updatePDFAnnot(v, a)
					}
					ui.Div(c, layout.Grow(1))
					if ui.Button(c, "完成").Clicked() {
						v.SelectedAnnot = ""
						c.Invalidate()
					}
				}, layout.Gap(8), layout.Middle())
			}, layout.Gap(10))
		}, layout.W(width-1), layout.Shrink(0), layout.PadVH(10, 12), layout.Gap(8)).Bg(p.Panel)
	})
}

func (s *Shell) pdfPropertySlider(c *ui.Context, title string, value *float64, low, high, step float64, readout string, apply func()) {
	p := s.palette()
	ui.Row(c, func() {
		label(c, title, 12, p.Ink2).Layout(layout.W(54))
		if ui.Slider(c, value, low, high).Step(step).A11yLabel(title).Layout(layout.Grow(1), layout.MinW(20)).Changed() {
			apply()
		}
		label(c, readout, 11, p.Ink3).NoWrap().Layout(layout.W(37), layout.Margin(geom.Insets{Left: 4}))
	}, layout.Gap(5), layout.Middle())
}

func (s *Shell) pdfPropertySelect(c *ui.Context, title string, value *string, options []ui.Option, apply func()) {
	ui.Row(c, func() {
		label(c, title, 12, s.palette().Ink2).Layout(layout.W(64))
		if ui.Select(c, value, options).A11yLabel(title).Layout(layout.W(110)).Changed() {
			apply()
		}
	}, layout.Middle())
}

func (s *Shell) drawPDFToolOptions(c *ui.Context, v *pdfDocument) {
	tool := pdfTool(v)
	hint := map[string]string{
		"pen": "按住拖动手绘，松开后可以继续画。", "rect": "拖动画出矩形。", "ellipse": "拖动画出椭圆。",
		"line": "拖动画直线，按住 Shift 保持水平或垂直。", "arrow": "拖动画箭头。", "text": "在页面上点一下，直接输入文字。",
		"crop":   "拖动选择要保留的区域，可应用到全部页面。",
		"redact": "拖动框住要隐藏的内容，最后点“应用密文”。",
		"img":    "在页面上点一下放入图片。", "link": "拖出链接区域，然后填写地址。", "st": "拖选文字加删除线。",
	}[tool]
	if hint == "" {
		return
	}
	p := s.palette()
	ui.Column(c, func() {
		label(c, pdfToolTitle(tool)+"工具", 11.5, p.Ink3)
		switch tool {
		case "pen", "rect", "ellipse", "line", "arrow", "text":
			if v.toolInk.A == 0 {
				v.toolInk = defaultPDFInk
			}
			ui.Row(c, func() {
				label(c, "颜色", 12, p.Ink2).Layout(layout.W(49))
				s.pdfColorChoices(c, pdfInkColors, pdfInkNames, v.toolInk, func(col color.NRGBA) { v.toolInk = col })
			}, layout.Gap(6), layout.Middle())
			if tool != "text" {
				if v.toolWidth == 0 {
					v.toolWidth = 2
				}
				s.pdfPropertySlider(c, "粗细", &v.toolWidth, 1, 10, 1, fmt.Sprintf("%.0f 磅", v.toolWidth), func() {})
			}
		}
		ui.Column(c, func() { label(c, hint, 12, p.Ink3) }, layout.Pad(8)).Bg(p.Panel2).Radius(6)
	}, layout.PadVH(10, 12), layout.Gap(8))
}

func (s *Shell) findSelectedPDFAnnot(v *pdfDocument) (pdfAnnotation, bool) {
	for _, a := range v.annotations {
		if a.ID == v.SelectedAnnot {
			return a, true
		}
	}
	return pdfAnnotation{Annot: engine.Annot{}}, false
}

func (s *Shell) drawPDFInfoDialog(c *ui.Context, v *pdfDocument) {
	if !v.infoOpen {
		return
	}
	widget.Dialog(c, &widget.DialogSpec{Title: "文档属性", OK: "关闭", NoCancel: true, Width: 450, Centered: true, Body: func(c *ui.Context, _ int) {
		p := s.palette()
		ui.Column(c, func() {
			for _, f := range [][2]string{{"文件", s.ws.Active().Title}, {"标题", v.Metadata.Title}, {"作者", v.Metadata.Author}, {"主题", v.Metadata.Subject}, {"页数", fmt.Sprint(len(v.Sizes))}, {"生成工具", v.Metadata.Producer}} {
				ui.Row(c, func() {
					label(c, f[0], 13, p.Ink3).Layout(layout.W(76))
					label(c, f[1], 13, p.Ink).Ellipsis().Layout(layout.Grow(1), layout.MinW(0))
				}, layout.Gap(8), layout.Middle())
			}
		}, layout.Pad(16), layout.Gap(10))
	}}, &v.infoOpen)
}

func pdfToolTitle(tool string) string {
	if tool == "crop" {
		return "裁剪"
	}
	return pdfTools[tool]
}

const pdfReplyDraftID ui.ID = 0x17893c5a99bee031

func (s *Shell) addPDFReply(v *pdfDocument, parent pdfAnnotation, reply string) {
	if _, err := v.Session.AddAnnot(context.Background(), parent.page, engine.Annot{
		Type: "note", Author: "我", Contents: reply, Rect: parent.Rect, ReplyTo: parent.ID, Color: parent.Color,
	}); err != nil {
		widget.Toast(err.Error())
		return
	}
	s.refreshPDFAnnots(v)
}
