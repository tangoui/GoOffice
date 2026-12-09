package shell

import (
	"fmt"
	"image/color"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"

	"gooffice/internal/core/kind"
	"gooffice/internal/core/ooxml/dml"
	"gooffice/internal/core/ooxml/pptx"
	"gooffice/internal/core/workspace"
	"gooffice/internal/ui/command"
	"gooffice/internal/ui/ribbon"
	"gooffice/internal/ui/slidepaint"
	"gooffice/internal/ui/slideview"
	"gooffice/internal/ui/widget"
)

var pptActions = map[string]string{
	"new": "新建幻灯片", "reset": "重置", "ins:text": "文本框", "ins:table": "表格", "ins:img": "图片", "ins:art": "艺术字",
	"ins:shape": "形状", "ins:chart": "图表", "b": "加粗", "i": "倾斜", "u": "下划线", "s": "删除线", "font": "字体", "size": "字号",
	"grow": "增大字号", "shrink": "减小字号", "color": "字体颜色", "fill": "形状填充", "line": "形状轮廓",
	"list": "项目符号", "olist": "编号", "indent": "增加缩进", "outdent": "减少缩进",
	"al:left": "左对齐", "al:center": "居中", "al:right": "右对齐", "al:justify": "两端对齐",
	"z:1": "上移一层", "z:-1": "下移一层", "z:top": "置于顶层", "z:bottom": "置于底层", "dup": "复制", "del": "删除",
	"size2": "大小和位置", "theme": "主题", "hide": "隐藏幻灯片", "view:normal": "普通", "view:sorter": "幻灯片浏览", "view:read": "阅读视图", "view:notes": "备注页",
	"clear": "清除格式", "group": "组合", "ungroup": "取消组合", "date": "日期", "style": "快速样式",
}

func (s *Shell) registerPPTCommands(add func(command.Command)) {
	s.registerPPTContext(add)
	s.registerPPTReview(add)
	s.registerPPTAnimation(add)
	for id, label := range pptActions {
		add(command.Command{ID: "p:" + id, Label: label, Enabled: func() bool { return s.activePPT() != nil },
			Run: func(arg string) { s.pptCommand(id, arg) }, Checked: func() bool { return s.pptChecked(id) }})
	}
	for _, name := range []string{"品牌蓝", "简白", "深夜", "暖橙"} {
		add(command.Command{ID: "p:theme:" + name, Label: name, Enabled: func() bool { return s.activePPT() != nil }, Run: func(string) { s.pptCommand("theme", name) }})
	}
	add(command.Command{ID: "brush", Label: "格式刷", Stage: "M5"})
	for _, item := range []struct{ id, label string }{{"pgrid", "网格线"}, {"pguide", "智能参考线"}, {"ploop", "循环放映"}} {
		add(command.Command{ID: "flag:" + item.id, Label: item.label, Enabled: func() bool { return s.activePPT() != nil },
			Run: func(string) { v := s.activePPT(); v.flags[item.id] = !v.flags[item.id] }, Checked: func() bool {
				v := s.activePPT()
				return v != nil && v.flags[item.id]
			}})
	}
}

func (s *Shell) pptChecked(action string) bool {
	v := s.activePPT()
	if v == nil || v.current() == nil {
		return false
	}
	switch action {
	case "hide":
		return v.current().Hidden
	case "view:normal":
		return v.viewMode == 0
	case "view:sorter":
		return v.viewMode == 1
	}
	if len(v.view().Selected) == 0 {
		return false
	}
	shape, ok := v.view().Shape(v.view().Selected[0]).(*pptx.SpShape)
	if !ok || shape.Text == nil || len(shape.Text.Paras) == 0 {
		return false
	}
	para := shape.Text.Paras[0]
	if value, yes := strings.CutPrefix(action, "al:"); yes {
		return para.Align == map[string]string{"left": "l", "center": "ctr", "right": "r", "justify": "just"}[value] || value == "left" && para.Align == ""
	}
	if len(para.Runs) == 0 {
		return false
	}
	run := para.Runs[0]
	switch action {
	case "b":
		return run.Bold
	case "i":
		return run.Italic
	case "u":
		return run.Underline == "sng"
	}
	return false
}

func (s *Shell) pptCommand(action, arg string) {
	v := s.activePPT()
	if v == nil || v.current() == nil {
		return
	}
	tab := s.ws.Active()
	did := false
	o := v.view()
	switch action {
	case "new":
		did = v.addSlide(nil)
	case "reset":
		did = v.applyLayout(v.current().Layout)
	case "ins:text":
		did = v.insertText("", false)
	case "ins:art":
		did = v.insertText("艺术字", true)
	case "ins:table":
		did = v.insertTable(3, 4)
	case "ins:shape":
		did = v.insertShape("rect")
	case "ins:chart":
		if err := v.insertChart(); err != nil {
			widget.Toast(err.Error())
		} else {
			did = true
		}
	case "ins:img":
		if s.pdf.pickImage != nil {
			data, err := s.pdf.pickImage()
			if err != nil {
				s.pdfDialogError(err)
			} else if !v.insertImage(data) {
				widget.Toast("无法读取图片")
			} else {
				did = true
			}
		}
	case "theme":
		did = v.switchTheme(arg)
	case "group":
		did = o.Group()
	case "ungroup":
		did = o.Ungroup()
	case "dup":
		did = o.Paste(o.Copy(), true)
	case "del":
		did = o.Delete()
	case "size2":
		v.openPPTSize(false)
	case "view:normal":
		v.viewMode = 0
	case "view:sorter":
		v.viewMode = 1
	case "view:read":
		v.viewMode = 2
	case "view:notes":
		v.viewMode = 3
	case "date":
		did = v.insertText(time.Now().Format("2006 年 1 月 2 日"), false)
	case "hide":
		o.Checkpoint()
		v.current().Hidden = !v.current().Hidden
		v.current().Touch()
		did = true
	default:
		if action, value, ok := strings.Cut(action, ":"); ok {
			switch action {
			case "z":
				did = o.ZOrder(map[string]string{"1": "forward", "-1": "backward", "top": "top", "bottom": "bottom"}[value])
			case "al":
				did = v.format(action, value)
			}
		} else {
			if arg == "" {
				arg = map[string]string{"color": "334155", "font": "微软雅黑", "size": "24", "fill": "theme", "line": "theme"}[action]
			}
			did = v.format(action, arg)
		}
	}
	if did {
		v.changed(tab)
	}
}

func (s *Shell) pptTabs(tab *workspace.Doc) []ribbon.Tab {
	tabs := ribbon.For(kind.PPT)
	if v := s.activePPT(); v != nil {
		tabs = slices.Clone(tabs)
		for i := range tabs {
			if tabs[i].Name == "视图" {
				tabs[i].Items = slices.Clone(tabs[i].Items)
				for j := range tabs[i].Items {
					if tabs[i].Items[j].Label == "阅读视图" {
						tabs[i].Items[j].Action = "p:view:read"
					}
				}
				tabs[i].Items = append(tabs[i].Items, ribbon.B("备注页", "notes", "p:view:notes"))
			}
		}
		for _, name := range v.contextTabs() {
			items := ribbon.Contextual(kind.PPT, name)
			switch name {
			case "图片工具":
				items = []ribbon.Item{
					ribbon.B("更换图片", "image", "p:photo:replace"),
					ribbon.B("裁剪", "crop", "p:photo:crop"),
					ribbon.B("旋转", "rotate", "", ribbon.Item{Dropdown: true}),
					ribbon.B("大小和位置", "crop", "p:size2"),
					ribbon.B("删除", "trash", "p:del"),
				}
			case "表格工具":
				items = []ribbon.Item{
					ribbon.B("底纹", "fill", "", ribbon.Item{Dropdown: true}),
					ribbon.B("插入", "table", "", ribbon.Item{Dropdown: true}),
					ribbon.B("删除", "trash", "", ribbon.Item{Dropdown: true}),
					ribbon.B("大小和位置", "crop", "p:size2"),
				}
			}
			tabs = append(tabs, ribbon.Tab{Name: name, Items: items})
		}
	}
	if !slices.ContainsFunc(tabs, func(it ribbon.Tab) bool { return it.Name == tab.RibbonTab }) {
		tab.RibbonTab = "开始"
	}
	return tabs
}

func (s *Shell) pptRibbonSelect(it ribbon.Item) string {
	v := s.activePPT()
	if v == nil || v.view() == nil || len(v.view().Selected) == 0 {
		return ""
	}
	shape, ok := v.view().Shape(v.view().Selected[0]).(*pptx.SpShape)
	if !ok || shape.Text == nil || len(shape.Text.Paras) == 0 || len(shape.Text.Paras[0].Runs) == 0 {
		return ""
	}
	r := shape.Text.Paras[0].Runs[0]
	if it.Label == "字体" {
		return r.Font
	}
	if it.Label == "字号" && r.SizeHundredthPt > 0 {
		return strconv.Itoa(r.SizeHundredthPt / 100)
	}
	return ""
}

type pptDialogState struct {
	open, deck          bool
	cropOpen, fieldOpen bool
	footer              string
	gallery             string
	params              [5]string
	anchor              geom.Rect
}

func (v *pptDocument) openPPTSize(deck bool) {
	v.dialog.deck, v.dialog.open = deck, true
	if deck {
		v.dialog.params[0] = fmt.Sprintf("%.2f", float64(v.p.SlideWEMU)/360000)
		v.dialog.params[1] = fmt.Sprintf("%.2f", float64(v.p.SlideHEMU)/360000)
		return
	}
	if len(v.view().Selected) == 0 {
		v.dialog.open = false
		return
	}
	f := v.view().Frame(v.view().Selected[0])
	v.dialog.params = [5]string{fmt.Sprintf("%.2f", f.W/v.view().Width*100), fmt.Sprintf("%.2f", f.H/v.view().Height*100),
		fmt.Sprintf("%.1f", f.Rotation), fmt.Sprintf("%.2f", f.X/v.view().Width*100), fmt.Sprintf("%.2f", f.Y/v.view().Height*100)}
}

func (s *Shell) drawPPTDialogs(c *ui.Context, v *pptDocument, tab *workspace.Doc) {
	if v.dialog.gallery != "" {
		s.drawPPTGallery(c, v, tab)
	}
	s.drawPPTExtraDialogs(c, v, tab)
	s.drawPPTChartEditor(c, v, tab)
	s.drawPPTSmartArtEditor(c, v, tab)
	s.drawPPTReview(c, v, tab)
	if !v.dialog.open {
		return
	}
	d := &v.dialog
	names := []string{"宽度 %", "高度 %", "旋转", "水平 %", "垂直 %"}
	title := "大小和位置"
	if d.deck {
		names = []string{"宽度（厘米）", "高度（厘米）"}
		title = "自定义幻灯片大小"
	}
	widget.Dialog(c, &widget.DialogSpec{Title: title, Width: 400, Body: func(c *ui.Context, _ int) {
		for i, name := range names {
			ui.Row(c, func() {
				label(c, name, 13, s.palette().Ink2).Layout(layout.W(108))
				ui.Input(c, &d.params[i]).A11yLabel(name).Layout(layout.Grow(1))
			}, layout.H(35), layout.Middle(), layout.Gap(10))
		}
	}, OnOK: func() bool {
		var n [5]float64
		for i := range names {
			value, err := strconv.ParseFloat(strings.TrimSpace(d.params[i]), 64)
			if err != nil {
				return false
			}
			n[i] = value
		}
		if d.deck {
			if !v.resizeSlides(int64(n[0]*360000), int64(n[1]*360000)) {
				return false
			}
		} else {
			o := v.view()
			if len(o.Selected) == 0 || n[0] <= 0 || n[1] <= 0 {
				return false
			}
			o.Checkpoint()
			o.SetFrame(o.Selected[0], slideview.Frame{X: n[3] * o.Width / 100, Y: n[4] * o.Height / 100, W: n[0] * o.Width / 100, H: n[1] * o.Height / 100, Rotation: n[2]})
		}
		v.changed(tab)
		return true
	}}, &d.open)
}

var pptShapeGroups = []struct {
	title         string
	labels, names []string
}{
	{"基本形状", []string{"矩形", "圆角矩形", "椭圆", "三角形", "直角三角形", "菱形", "五边形", "六边形", "五角星", "心形", "云形", "图文框"},
		[]string{"rect", "roundRect", "ellipse", "triangle", "rtTriangle", "diamond", "pentagon", "hexagon", "star5", "heart", "cloud", "frame"}},
	{"线条与箭头", []string{"直线", "箭头", "右箭头", "双向箭头", "上箭头", "燕尾形"},
		[]string{"line", "straightConnector1", "rightArrow", "leftRightArrow", "upArrow", "chevron"}},
	{"标注", []string{"对话气泡", "椭圆标注", "大括号"}, []string{"wedgeRectCallout", "wedgeEllipseCallout", "bracePair"}},
}

func (s *Shell) drawShapeGrid(c *ui.Context, k kind.Kind, pick func(string)) {
	p := s.palette()
	ui.Column(c, func() {
		for _, group := range pptShapeGroups {
			label(c, group.title, 11, p.Ink3)
			for start := 0; start < len(group.names); start += 8 {
				ui.Row(c, func() {
					for i := start; i < min(start+8, len(group.names)); i++ {
						name := group.names[i]
						box := ui.Div(c, layout.Size(28, 28)).Radius(5).Paint(func(l *paint.List, r geom.Rect) {
							ops := slidepaint.PresetPath(name, 16, 12, nil)
							path := slidepaint.PresetOutline(ops)
							l.StrokePath(path.Transformed(1, r.X+6, r.Y+8), paint.StrokeStyle{Width: 1.2}, p.Ink2)
							if name == "straightConnector1" {
								l.Line(geom.Pt(r.X+17, r.Y+20), geom.Pt(r.X+22, r.Y+20), 1.2, p.Ink2)
								l.Line(geom.Pt(r.X+22, r.Y+15), geom.Pt(r.X+22, r.Y+20), 1.2, p.Ink2)
							}
						})
						if buttonHit(c, box, group.labels[i], false, p.KindSoft(k)).Clicked {
							pick(name)
						}
					}
				}, layout.Gap(3))
			}
		}
	}, layout.W(248), layout.Gap(3))
}

func (s *Shell) drawPPTGallery(c *ui.Context, v *pptDocument, tab *workspace.Doc) {
	d := &v.dialog
	p := s.palette()
	mode := d.gallery
	var popup *ui.Box
	close := func() { d.gallery = ""; c.Invalidate() }
	popup = ui.Overlay(c, ui.OverlayOptions{Place: ui.BottomStart, AnchorRect: d.anchor, Offset: 2}, func() {
		switch mode {
		case "形状":
			s.drawShapeGrid(c, kind.PPT, func(name string) {
				if v.insertShape(name) {
					v.changed(tab)
				}
				close()
			})

		case "版式", "新建幻灯片":
			for start := 0; start < len(v.p.Layouts); start += 3 {
				ui.Row(c, func() {
					for _, template := range v.p.Layouts[start:min(start+3, len(v.p.Layouts))] {
						title := pptLayoutName(template)
						box := ui.Column(c, func() {
							ui.Div(c, layout.Size(108, 61)).Bg(p.Paper).Border(1, p.Line).Radius(3).Paint(func(l *paint.List, r geom.Rect) {
								for _, s := range template.Shapes {
									if shape, ok := s.(*pptx.SpShape); ok && shape.Placeholder != nil {
										g := slidepaint.ShapeTransform(&pptx.Slide{Layout: template}, v.p, shape)
										l.StrokeDashed(geom.R(r.X+float32(g.OffX)/float32(v.p.SlideWEMU)*r.W, r.Y+float32(g.OffY)/float32(v.p.SlideHEMU)*r.H,
											float32(g.ExtCX)/float32(v.p.SlideWEMU)*r.W, float32(g.ExtCY)/float32(v.p.SlideHEMU)*r.H), geom.Rad(1), 1, p.Line2, []float32{3, 2})
									}
								}
							})
							label(c, title, 12, p.Ink2)
						}, layout.Size(120, 89), layout.AlignItems(layout.AlignCenter), layout.Center(), layout.Gap(5)).Radius(6)
						if buttonHit(c, box, title, false, p.Hover).Clicked {
							changed := false
							if mode == "版式" {
								changed = v.applyLayout(template)
							} else {
								changed = v.addSlide(template)
							}
							if changed {
								v.changed(tab)
							}
							close()
						}
					}
				}, layout.Gap(8))
			}
		case "表格":
			label(c, "插入表格", 12, p.Ink2)
			for rows := 1; rows <= 8; rows++ {
				ui.Row(c, func() {
					for cols := 1; cols <= 10; cols++ {
						box := ui.Div(c, layout.Size(20, 20)).Bg(p.Panel).Border(1, p.Line2)
						hit := buttonHit(c, box, fmt.Sprintf("%d 行 %d 列", rows, cols), false, p.KindSoft(kind.PPT))
						if hit.Clicked {
							if v.insertTable(rows, cols) {
								v.changed(tab)
							}
							close()
						}
					}
				}, layout.Gap(3))
			}
		}
	}, layout.Pad(10), layout.Gap(6)).Bg(p.Panel).Radius(9).Border(1, p.Line).Shadow(paperShadow())
	popup.Interact(0)
	for _, event := range c.PointerEvents() {
		if event.Kind == input.Press && !popup.Rect().Contains(event.Pos) && !d.anchor.Contains(event.Pos) {
			close()
		}
	}
}

func pptLayoutName(l *pptx.Layout) string {
	if title := map[string]string{"title": "标题幻灯片", "obj": "标题和内容", "twoObj": "两栏内容", "titleOnly": "仅标题", "blank": "空白", "twoTxTwoObj": "比较"}[l.Kind]; title != "" {
		return title
	}
	return l.Name
}

func (s *Shell) pptGallerySwatch(l *paint.List, r geom.Rect, name string) {
	style := pptThemes[name]
	ink := slidepaint.ResolveColor(pptRGB(style.cover), nil, nil)
	if name == "品牌蓝" || name == "暖橙" {
		edge := slidepaint.ResolveColor(pptRGB(style.accent), nil, nil)
		l.LinearStops(r, geom.Rad(3), geom.Pt(r.X, r.Y), geom.Pt(r.X+r.W, r.Y+r.H), paint.Stop{Offset: 0, Color: ink}, paint.Stop{Offset: 1, Color: edge})
	} else {
		l.Fill(r, geom.Rad(3), ink)
		l.Stroke(r, geom.Rad(3), 1, color.NRGBA{R: 221, G: 221, B: 221, A: 255})
	}
}

func (s *Shell) drawPPTExtraDialogs(c *ui.Context, v *pptDocument, tab *workspace.Doc) {
	d := &v.dialog
	widget.Dialog(c, &widget.DialogSpec{Title: "裁剪", Width: 380, Body: func(c *ui.Context, _ int) {
		for i, name := range []string{"左侧 %", "顶部 %", "右侧 %", "底部 %"} {
			ui.Row(c, func() {
				label(c, name, 13, s.palette().Ink2).Layout(layout.W(100))
				ui.Input(c, &d.params[i]).A11yLabel(name).Layout(layout.Grow(1))
			}, layout.H(36), layout.Middle())
		}
	}, OnOK: func() bool {
		if !v.applyCrop() {
			return false
		}
		v.changed(tab)
		return true
	}}, &d.cropOpen)
	widget.Dialog(c, &widget.DialogSpec{Title: "页眉页脚", Width: 420, Body: func(c *ui.Context, _ int) {
		label(c, "页脚", 13, s.palette().Ink2)
		ui.Input(c, &d.footer).A11yLabel("页脚").Layout(layout.Grow(1))
	}, OnOK: func() bool {
		if d.footer == "" {
			return true
		}
		view := v.view()
		view.Checkpoint()
		x := v.fraction(.05, .91, .9, .08)
		view.Add(&pptx.SpShape{Name: "页脚", Xfrm: x, Text: &dml.TextBody{Paras: []dml.Para{{Runs: []dml.Run{{Text: d.footer, SizeHundredthPt: 1000}}}}}})
		v.changed(tab)
		return true
	}}, &d.fieldOpen)
}
