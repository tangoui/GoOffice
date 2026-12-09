package shell

import (
	"fmt"
	"math"
	"slices"
	"strconv"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"

	"gooffice/internal/core/ooxml/dml"
	"gooffice/internal/core/ooxml/pptx"
	"gooffice/internal/ui/command"
	"gooffice/internal/ui/ribbon"
	"gooffice/internal/ui/slidepaint"
	"gooffice/internal/ui/slideview"
	"gooffice/internal/ui/widget"
)

func (s *Shell) pptRibbonState(it ribbon.Item, enabled bool, stage string) (bool, string) {
	if it.Action == "brush" {
		return true, ""
	}
	if it.Action != "" {
		return enabled, stage
	}
	switch it.Label {
	case "形状", "版式", "排列", "符号", "配色方案", "背景", "幻灯片大小", "对齐", "旋转", "形状效果",
		"文本对齐", "文字方向", "艺术字样式", "表格", "底纹", "插入", "删除", "复制", "剪切", "粘贴", "页眉页脚":
		return true, ""
	case "效果选项", "速度 0.7 秒":
		return true, ""
	case "声音":
		return false, "M5"
	case "音频", "视频", "比较", "拼写检查", "新建批注", "节":
		return false, "M5"
	}
	return enabled, stage
}
func (s *Shell) pptRibbonClick(c *ui.Context, r geom.Rect, it ribbon.Item) bool {
	v := s.activePPT()
	if v == nil || v.current() == nil {
		return false
	}
	if it.Action == "brush" {
		if len(v.view().Selected) > 0 {
			if shape, ok := v.view().Shape(v.view().Selected[0]).(*pptx.SpShape); ok {
				style := *shape
				style.Text = slideview.CloneText(shape.Text)
				v.brush = &style
			}
		}
		return true
	}
	if it.Label == "粘贴" {
		s.usePPTClipboard(c, v, "粘贴")
		return true
	}
	if it.Kind == ribbon.Select || (it.Action == "" && it.Dropdown) {
		return s.openPPTDropdown(c, r, it.Label)
	}
	if it.Action == "" {
		switch it.Label {
		case "速度 0.7 秒":
			return s.openPPTAnimationMenu(c, r, it.Label)
		case "复制", "剪切", "粘贴":
			s.usePPTClipboard(c, v, it.Label)
			return true
		case "页眉页脚":
			v.dialog.fieldOpen = true
			return true
		}
	}
	return false
}

func (s *Shell) openPPTDropdown(c *ui.Context, r geom.Rect, title string) bool {
	v := s.activePPT()
	if v == nil || v.current() == nil {
		return false
	}
	tab := s.ws.Active()
	view := v.view()
	run := func(name, icon string, f func() bool) widget.MenuItem {
		return widget.MenuItem{Label: name, Icon: icon, Run: func() {
			if f() {
				v.changed(tab)
			}
			c.Invalidate()
		}}
	}
	act := func(name, icon, id, arg string) widget.MenuItem {
		return widget.MenuItem{Label: name, Icon: icon, Run: func() { s.pptCommand(id, arg); c.Invalidate() }}
	}
	var items []widget.MenuItem
	switch title {
	case "形状", "版式", "新建幻灯片", "表格":
		v.dialog.gallery, v.dialog.anchor = title, r
		c.Invalidate()
		return true
	case "字体", "字号":
		values := []string{"微软雅黑", "黑体", "宋体", "楷体", "Arial"}
		id := "font"
		if title == "字号" {
			values = []string{"8", "10", "12", "14", "16", "18", "20", "24", "28", "32", "36", "40", "48", "60", "72"}
			id = "size"
		}
		for _, v := range values {
			items = append(items, act(v, "", id, v))
		}
	case "文本框":
		items = []widget.MenuItem{
			act("横排文本框", "textbox", "ins:text", ""),
			run("竖排文本框", "textbox", func() bool {
				if !v.insertText("", false) {
					return false
				}
				return v.format("vertical", "vert")
			}),
		}
	case "图片":
		items = []widget.MenuItem{act("本机图片…", "image", "ins:img", "")}
	case "字体颜色", "形状填充", "形状轮廓", "背景", "底纹", "艺术字样式":
		id := map[string]string{"字体颜色": "color", "形状填充": "fill", "形状轮廓": "line", "背景": "background", "底纹": "table-fill", "艺术字样式": "color"}[title]
		for _, col := range []struct{ label, value string }{{"黑色", "0F172A"}, {"白色", "FFFFFF"}, {"蓝色", "1E4FD8"}, {"浅蓝", "DBEAFE"}, {"红色", "E5484D"}, {"橙色", "EA580C"}, {"绿色", "1F9D55"}, {"紫色", "7C5CFF"}} {
			pick := run(col.label, "", func() bool { return v.applyPPTColor(id, col.value) })
			swatch := slidepaint.ResolveColor(pptRGB(col.value), nil, nil)
			pick.Swatch = &swatch
			items = append(items, pick)
		}
		items = append(items, run("跟随主题", "", func() bool { return v.applyPPTColor(id, "theme") }))
		if id == "fill" || id == "line" {
			items = append(items, run(map[string]string{"fill": "无填充", "line": "无线条"}[id], "", func() bool { return v.applyPPTColor(id, "none") }))
		}
		if id == "background" {
			items = append(items, run("应用到全部", "check", func() bool {
				v.recordDeck()
				bg := v.current().Background
				for _, s := range v.p.Slides {
					s.Background = bg
					s.Touch()
					v.versions[s]++
				}
				clear(v.thumbs)
				return true
			}))
		}
	case "效果选项":
		return s.openPPTAnimationMenu(c, r, title)
	case "配色方案", "更多样式":
		if title == "更多样式" && tab.RibbonTab == "动画" {
			return s.openPPTAnimationMenu(c, r, title)
		}
		for _, name := range []string{"品牌蓝", "简白", "深夜", "暖橙"} {
			items = append(items, act(name, "", "theme", name))
		}
	case "幻灯片大小":
		items = []widget.MenuItem{
			run("宽屏（16:9）", "paper", func() bool { return v.resizeSlides(12192000, 6858000) }),
			run("标准（4:3）", "paper", func() bool { return v.resizeSlides(9144000, 6858000) }),
			{Separator: true}, {Label: "自定义大小…", Run: func() { v.openPPTSize(true); c.Invalidate() }},
		}
	case "排列", "对齐", "旋转":
		align := func() []widget.MenuItem {
			var options []widget.MenuItem
			for _, op := range []struct{ name, id string }{{"左对齐", "left"}, {"水平居中", "center"}, {"右对齐", "right"}, {"顶端对齐", "top"}, {"垂直居中", "middle"}, {"底端对齐", "bottom"}, {"横向分布", "distH"}, {"纵向分布", "distV"}} {
				options = append(options, run(op.name, "", func() bool { return view.Align(op.id) }))
			}
			return options
		}
		rotate := func() []widget.MenuItem {
			var options []widget.MenuItem
			for _, op := range []struct {
				name  string
				delta int
				h, v  bool
			}{{"向右旋转 90°", 90, false, false}, {"向左旋转 90°", 270, false, false}, {"水平翻转", 0, true, false}, {"垂直翻转", 0, false, true}} {
				options = append(options, run(op.name, "rotate", func() bool {
					if len(view.Selected) == 0 {
						return false
					}
					view.Checkpoint()
					for _, id := range view.Selected {
						if x := slideview.Xfrm(view.Shape(id)); x != nil {
							x.RotDeg60k = (x.RotDeg60k + op.delta*60000) % 21600000
							x.FlipH, x.FlipV = x.FlipH != op.h, x.FlipV != op.v
						}
					}
					v.current().Touch()
					return true
				}))
			}
			return options
		}
		switch title {
		case "对齐":
			items = align()
		case "旋转":
			items = rotate()
		default:
			items = []widget.MenuItem{act("置于顶层", "up", "z:top", ""), act("置于底层", "down", "z:bottom", ""),
				act("上移一层", "up", "z:1", ""), act("下移一层", "down", "z:-1", ""),
				{Label: "对齐", Icon: "layout", Sub: align}, {Label: "旋转", Icon: "rotate", Sub: rotate},
				act("组合", "", "group", ""), act("取消组合", "", "ungroup", "")}
		}
	case "符号":
		for _, value := range []string{"©", "®", "™", "✓", "★", "∞", "±", "×", "μ", "Ω", "€", "¥", "→"} {
			items = append(items, run(value, "", func() bool {
				if v.edit != nil {
					return v.writeText(value)
				}
				return v.insertText(value, false)
			}))
		}
		items = append(items, act("日期", "calendar", "date", ""))
	case "文本对齐":
		for _, op := range []struct{ name, anchor string }{{"顶端对齐", "t"}, {"中部对齐", "ctr"}, {"底端对齐", "b"}} {
			items = append(items, run(op.name, "", func() bool { return v.format("anchor", op.anchor) }))
		}
	case "文字方向":
		items = []widget.MenuItem{run("横排", "", func() bool { return v.format("vertical", "horz") }), run("竖排", "", func() bool { return v.format("vertical", "vert") })}
	case "插入", "删除":
		if tab.RibbonTab != "表格工具" {
			return false
		}
		for _, op := range []struct {
			name     string
			row, add bool
		}{{title + "行", true, title == "插入"}, {title + "列", false, title == "插入"}} {
			items = append(items, run(op.name, "table", func() bool { return v.changePPTTable(op.row, op.add) }))
		}
		if title == "删除" {
			items = append(items, act("删除表格", "trash", "del", ""))
		}
	case "形状效果":
		items = []widget.MenuItem{run("无效果", "", func() bool { return v.setPPTShadow(false) }), run("外部阴影", "", func() bool { return v.setPPTShadow(true) })}
	default:
		return false
	}
	widget.OpenMenu(c, title, items, geom.Pt(r.X, r.Y+r.H+3))
	return true
}

func (v *pptDocument) applyPPTColor(action, value string) bool {
	switch action {
	case "background":
		v.view().Checkpoint()
		bg := dml.Paint{}
		if value != "theme" {
			bg = dml.Paint{Kind: "solidFill", Color: pptRGB(value)}
		}
		v.current().Background = bg
		v.current().Touch()
		return true
	case "table-fill":
		frame := v.pptTable()
		if frame == nil {
			return false
		}
		v.view().Checkpoint()
		for i := range frame.Table.Rows {
			for j := range frame.Table.Rows[i].Cells {
				p := pptRGB(value)
				if value == "theme" {
					p = pptAccent()
				}
				frame.Table.Rows[i].Cells[j].Fill = dml.Paint{Kind: "solidFill", Color: p}
			}
		}
		v.current().Touch()
		return true
	default:
		return v.format(action, value)
	}
}
func (v *pptDocument) pptTable() *pptx.GraphicFrame {
	if len(v.view().Selected) != 1 {
		return nil
	}
	frame, _ := v.view().Shape(v.view().Selected[0]).(*pptx.GraphicFrame)
	if frame != nil && frame.Table != nil {
		return frame
	}
	return nil
}
func (v *pptDocument) changePPTTable(row, add bool) bool {
	frame := v.pptTable()
	if frame == nil {
		return false
	}
	t := frame.Table
	if (row && !add && len(t.Rows) <= 1) || (!row && !add && len(t.ColumnWidthsEMU) <= 1) {
		return false
	}
	v.view().Checkpoint()
	if row {
		if add {
			row := pptx.TableRow{HeightEMU: frame.Xfrm.ExtCY / int64(len(t.Rows)+1), Cells: make([]pptx.TableCell, len(t.ColumnWidthsEMU))}
			t.Rows = append(t.Rows, row)
		} else {
			t.Rows = t.Rows[:len(t.Rows)-1]
		}
	} else if add {
		t.ColumnWidthsEMU = append(t.ColumnWidthsEMU, frame.Xfrm.ExtCX/int64(len(t.ColumnWidthsEMU)+1))
		for i := range t.Rows {
			t.Rows[i].Cells = append(t.Rows[i].Cells, pptx.TableCell{})
		}
	} else {
		t.ColumnWidthsEMU = t.ColumnWidthsEMU[:len(t.ColumnWidthsEMU)-1]
		for i := range t.Rows {
			if len(t.Rows[i].Cells) > 1 {
				t.Rows[i].Cells = t.Rows[i].Cells[:len(t.Rows[i].Cells)-1]
			}
		}
	}
	v.current().Touch()
	return true
}
func (v *pptDocument) setPPTShadow(shadow bool) bool {
	if len(v.view().Selected) == 0 {
		return false
	}
	v.view().Checkpoint()
	for _, id := range v.view().Selected {
		if shape, ok := v.view().Shape(id).(*pptx.SpShape); ok {
			shape.OuterShadow = shadow
		}
	}
	v.current().Touch()
	return true
}

func (s *Shell) usePPTClipboard(c *ui.Context, v *pptDocument, action string) {
	switch action {
	case "复制", "剪切":
		s.pptClipboard.shapes = v.view().Copy()
		s.pptClipboard.slide = v.current()
		if action == "剪切" && v.view().Delete() {
			v.changed(s.ws.Active())
		}
	case "粘贴":
		if v.pasteObjects(s.pptClipboard.slide, s.pptClipboard.shapes) {
			v.changed(s.ws.Active())
		}
	}
	c.Invalidate()
}

func (s *Shell) registerPPTContext(add func(command.Command)) {
	for id, label := range map[string]string{"p:photo:replace": "更换图片", "p:photo:crop": "裁剪"} {
		add(command.Command{ID: id, Label: label, Enabled: func() bool { return s.activePPT() != nil }, Run: func(string) {
			v := s.activePPT()
			if len(v.view().Selected) != 1 {
				return
			}
			img, ok := v.view().Shape(v.view().Selected[0]).(*pptx.Pic)
			if !ok {
				return
			}
			if id == "p:photo:crop" {
				v.dialog.cropOpen = true
				l, t, r, b := img.Crop()
				for i, value := range []string{l, t, r, b} {
					n, _ := strconv.Atoi(value)
					v.dialog.params[i] = fmt.Sprintf("%.2f", float64(n)/1000)
				}
			} else if s.pdf.pickImage != nil {
				data, err := s.pdf.pickImage()
				if err != nil {
					s.pdfDialogError(err)
					return
				}
				v.view().Checkpoint()
				if err := v.current().ReplacePicture(img, data); err != nil {
					widget.Toast(err.Error())
					return
				}
				clear(v.images)
				v.changed(s.ws.Active())
			}
		}})
	}
}

func (v *pptDocument) applyCrop() bool {
	if len(v.view().Selected) != 1 {
		return false
	}
	img, ok := v.view().Shape(v.view().Selected[0]).(*pptx.Pic)
	if !ok {
		return false
	}
	var values [4]int
	for i := range values {
		n, err := strconv.ParseFloat(v.dialog.params[i], 64)
		if err != nil || math.IsNaN(n) || n < 0 || n >= 100 {
			return false
		}
		values[i] = int(n * 1000)
	}
	if values[0]+values[2] >= 100000 || values[1]+values[3] >= 100000 {
		return false
	}
	v.view().Checkpoint()
	img.SetCrop(values)
	clear(v.images)
	v.current().Touch()
	return true
}

type pptClipboardState struct {
	shapes []pptx.Shape
	slide  *pptx.Slide
}

func (v *pptDocument) pasteObjects(source *pptx.Slide, objects []pptx.Shape) bool {
	shapes := slideview.CloneShapes(objects)
	if len(shapes) == 0 {
		return false
	}
	if err := v.current().ImportShapeLinks(source, shapes); err != nil {
		widget.Toast("粘贴失败：" + err.Error())
		return false
	}
	return v.view().Paste(shapes, false)
}

func (s *Shell) pptStageMenu(c *ui.Context, v *pptDocument, point slideview.Point, at geom.Point) {
	view := v.view()
	tab := s.ws.Active()
	id := view.Hit(point)
	var items []widget.MenuItem
	action := func(title, icon, shortcut string, run func()) widget.MenuItem {
		return widget.MenuItem{Label: title, Icon: icon, Shortcut: shortcut, Run: func() { run(); c.Invalidate() }}
	}
	command := func(title, icon, shortcut, id string) widget.MenuItem {
		return action(title, icon, shortcut, func() { s.run(c, id) })
	}
	paste := action("粘贴", "paste", "⌘V", func() { s.usePPTClipboard(c, v, "粘贴") })
	paste.Disabled = len(s.pptClipboard.shapes) == 0
	if id != 0 {
		if !slices.Contains(view.Selected, id) {
			view.Selected = []int{id}
		}
		items = []widget.MenuItem{
			action("剪切", "cut", "⌘X", func() { s.usePPTClipboard(c, v, "剪切") }),
			action("复制", "copy", "⌘C", func() { s.usePPTClipboard(c, v, "复制") }),
			paste, command("删除", "trash", "⌫", "p:del"), {Separator: true},
		}
		if _, ok := view.Shape(id).(*pptx.SpShape); ok {
			items = append(items, action("编辑文字", "text", "↵", func() { v.startText(id, point, true); c.SetFocus(v.focus) }))
		} else if v.chartFrame(id) != nil {
			items = append(items, action("编辑图表数据", "chart", "", func() { v.openChartEditor(id) }))
		} else if v.smartArtFrame(id) != nil {
			items = append(items, action("编辑 SmartArt 文字", "text", "", func() { v.openSmartArtEditor(id) }))
		}
		items = append(items, command("置于顶层", "up", "", "p:z:top"), command("置于底层", "down", "", "p:z:bottom"),
			command("组合", "layout", "", "p:group"), command("取消组合", "layout", "", "p:ungroup"),
			action("对齐", "layout", "", func() { s.openPPTDropdown(c, geom.R(at.X, at.Y, 1, 1), "对齐") }),
			command("大小和位置…", "crop", "", "p:size2"),
			action("设置对象格式", "fill", "", func() {
				if tabs := v.contextTabs(); len(tabs) > 0 {
					tab.RibbonTab = tabs[0]
				}
			}))
	} else {
		view.Selected = nil
		items = []widget.MenuItem{paste, {Separator: true},
			action("版式", "layout", "", func() { s.openPPTDropdown(c, geom.R(at.X, at.Y, 1, 1), "版式") }),
			action("设置背景格式", "fill", "", func() { s.openPPTDropdown(c, geom.R(at.X, at.Y, 1, 1), "背景") }),
			command("新建幻灯片", "newslide", "", "p:new"),
		}
	}
	widget.OpenMenu(c, "幻灯片", items, at)
}
