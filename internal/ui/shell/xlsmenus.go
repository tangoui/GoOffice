package shell

import (
	"fmt"
	"strconv"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/layout"

	"gooffice/internal/core/sheet"
	"gooffice/internal/ui/ribbon"
	"gooffice/internal/ui/widget"
)

func (s *Shell) xlsRibbonState(it ribbon.Item, enabled, checked bool, stage string) (bool, bool, string) {
	x := s.activeXLS()
	if it.Pressed != "" && it.Pressed != "always" {
		checked = x.commandChecked(it.Pressed)
	}
	if it.Action != "" {
		return enabled, checked, stage
	}
	switch it.Label {
	case "粘贴", "复制", "剪切", "表格样式", "插入", "删除", "格式", "填充",
		"常用函数", "财务", "逻辑", "文本", "日期时间", "查找引用", "名称管理器", "普通", "分页预览", "护眼模式", "保护工作表":
		return true, checked, ""
	}
	return false, checked, "M5"
}

func (x *xlsDocument) ribbonValue(it ribbon.Item, fallback string) string {
	st := x.activeStyle()
	switch it.Action {
	case "x:font":
		if st.Font.Name != "" && st.Font.Name != "Calibri" {
			return st.Font.Name
		}
	case "x:size":
		if st.Font.Size > 0 {
			return strconv.FormatFloat(st.Font.Size, 'f', -1, 64)
		}
	case "x:fmt":
		for i, code := range xlsFormatCodes {
			if st.NumFmt == code {
				return xlsFormatNames[i]
			}
		}
	}
	return fallback
}

func (s *Shell) runXLSRibbon(c *ui.Context, label string) {
	x := s.activeXLS()
	ws, view := x.current()
	switch label {
	case "普通":
		view.eye = false
	case "分页预览":
		x.openPrint()
	case "护眼模式":
		view.eye = !view.eye
	case "保护工作表":
		x.openProtection(ws.Name())
	case "名称管理器":
		x.namesOpen = true
	case "剪切", "复制":
		s.copyXLS(c, x, label == "剪切")
	}
	c.Invalidate()
}

func (s *Shell) xlsMenu(c *ui.Context, x *xlsDocument, title string) []widget.MenuItem {
	ws, v := x.current()
	m := func(label, icon string, fn func()) widget.MenuItem {
		return widget.MenuItem{Label: label, Icon: icon, Run: fn}
	}
	op := func(label, icon string, fn func() error) widget.MenuItem {
		return m(label, icon, func() { xlsToast(fn()) })
	}
	sep := widget.MenuItem{Separator: true}
	switch title {
	case "剪切", "复制":
		return []widget.MenuItem{m(title, map[string]string{"剪切": "cut", "复制": "copy"}[title], func() { s.copyXLS(c, x, title == "剪切") })}
	case "粘贴":
		return []widget.MenuItem{
			m("粘贴", "paste", func() { s.pasteXLS(c, x, false) }),
			m("选择性粘贴…", "", func() { s.pasteXLS(c, x, true) }),
		}
	case "字体", "字号", "数字格式":
		options := xlsFontNames
		action := "x:font"
		if title == "字号" {
			options = []string{"8", "9", "10", "11", "12", "14", "16", "18", "20", "24", "28", "36"}
			action = "x:size"
		}
		if title == "数字格式" {
			options = xlsFormatNames
			action = "x:fmt"
		}
		items := make([]widget.MenuItem, 0, len(options))
		for _, o := range options {
			entry := op(o, "", func() error { return x.runCommand(action, action[2:]+":"+o) })
			items = append(items, entry)
		}
		return items
	case "边框":
		pairs := [][2]string{{"下框线", "b"}, {"上框线", "t"}, {"左框线", "l"}, {"右框线", "r"}, {"无框线", "none"}, {"所有框线", "all"}, {"外侧框线", "outer"}, {"粗外侧框线", "thick"}, {"粗下框线", "bb"}, {"内部框线", "inner"}}
		items := make([]widget.MenuItem, 0, len(pairs)+2)
		for _, p := range pairs {
			items = append(items, op(p[0], "border", func() error { return x.applyBorder(p[1]) }))
		}
		return append(items, sep, m("其他边框…", "border", func() { x.openFormat(3) }))
	case "字体颜色", "填充颜色":
		return s.xlsColorMenu(x, title == "填充颜色")
	case "合并居中":
		var items []widget.MenuItem
		for _, p := range [][2]string{{"合并居中", "center"}, {"合并单元格", "same"}, {"合并内容", "content"}, {"按行合并", "rows"}, {"取消合并单元格", "un"}} {
			items = append(items, op(p[0], "merge", func() error { return x.mergeSelection(p[1]) }))
		}
		return items
	case "排序":
		return []widget.MenuItem{
			op("升序", "up", func() error { return x.sortRegion(x.dataRegion(), true, []sheet.SortKey{{Col: v.Active().Col}}) }),
			op("降序", "down", func() error {
				return x.sortRegion(x.dataRegion(), true, []sheet.SortKey{{Col: v.Active().Col, Desc: true}})
			}),
			sep, m("自定义排序…", "sort", x.openSort),
		}
	case "冻结窗格":
		at := v.Active()
		return []widget.MenuItem{
			op("冻结窗格", "freeze", func() error { return x.setFreeze(at.Row, at.Col) }),
			op("冻结首行", "", func() error { return x.setFreeze(1, 0) }),
			op("冻结首列", "", func() error { return x.setFreeze(0, 1) }),
			sep, op("取消冻结窗格", "", func() error { return x.setFreeze(0, 0) }),
		}
	case "填充":
		return []widget.MenuItem{
			op("向下填充", "filld", func() error { return x.fillSelected(true) }),
			op("向右填充", "", func() error { return x.fillSelected(false) }), sep,
			m("序列…", "", x.openSeries),
		}
	case "求和", "自动求和":
		var items []widget.MenuItem
		for _, pair := range [][2]string{{"SUM", "求和"}, {"AVERAGE", "平均值"}, {"COUNT", "计数"}, {"MAX", "最大值"}, {"MIN", "最小值"}} {
			items = append(items, op(pair[1], "sum", func() error { return x.autoSum(pair[0]) }))
		}
		return append(items, sep, m("其他函数…", "fx", func() { x.openFunctions("") }))
	case "查找":
		return []widget.MenuItem{
			m("查找", "find", func() { x.openFind("查找") }), m("替换", "conv", func() { x.openFind("替换") }), m("定位", "next", func() { x.openFind("定位") }),
		}
	case "插入":
		return []widget.MenuItem{
			op("在上方插入行", "insrow", func() error { return x.changeAxis(true, true, false) }),
			op("在下方插入行", "", func() error { return x.changeAxis(true, true, true) }),
			op("在左侧插入列", "", func() error { return x.changeAxis(false, true, false) }),
			op("在右侧插入列", "", func() error { return x.changeAxis(false, true, true) }), sep,
			m("插入单元格…", "", func() { x.openStructure(true) }),
			op("插入工作表", "inspage", func() error { return x.addSheet(len(x.sheetNames())) }),
		}
	case "删除":
		return []widget.MenuItem{
			op("删除行", "delrow", func() error { return x.changeAxis(true, false, false) }),
			op("删除列", "", func() error { return x.changeAxis(false, false, false) }), sep,
			m("删除单元格…", "", func() { x.openStructure(false) }),
			m("删除工作表", "delpage", func() { x.deleteTab, x.deleteOpen = ws.Name(), true }),
		}
	case "格式":
		return []widget.MenuItem{
			{Label: "单元格大小", Header: true},
			m("行高…", "", func() { x.openSize(true) }),
			m("最适合的行高", "", func() { a, _, b, _ := v.Primary().Limits(); s.xlsAutoFit(c, x, true, a, b) }),
			m("列宽…", "", func() { x.openSize(false) }),
			m("最适合的列宽", "", func() { _, a, _, b := v.Primary().Limits(); s.xlsAutoFit(c, x, false, a, b) }), sep,
			{Label: "隐藏与取消隐藏", Sub: func() []widget.MenuItem {
				return []widget.MenuItem{
					op("隐藏行", "", func() error { return x.hideAxis(true, true) }),
					op("隐藏列", "", func() error { return x.hideAxis(false, true) }),
					op("取消隐藏行", "", func() error { return x.hideAxis(true, false) }),
					op("取消隐藏列", "", func() error { return x.hideAxis(false, false) }),
				}
			}}, sep, m("设置单元格格式…", "grid", func() { x.openFormat(0) }),
		}
	case "条件格式":
		return s.xlsConditionMenu(x)
	case "表格样式":
		var items []widget.MenuItem
		for _, variant := range [][3]string{{"蓝色表格", "4472C4", "DDEBF7"}, {"绿色表格", "70AD47", "E2EFDA"}, {"橙色表格", "ED7D31", "FCE4D6"}, {"灰色表格", "7F7F7F", "EDEDED"}} {
			items = append(items, op(variant[0], "table", func() error { return x.tableStyle(variant[1], variant[2]) }))
		}
		return append(items, sep, op("清除表格样式", "clear", func() error { return x.tableStyle("", "") }))
	case "常用函数", "财务", "逻辑", "文本", "日期时间", "查找引用":
		category := title
		if category == "常用函数" {
			category = "常用"
		}
		var items []widget.MenuItem
		for _, fn := range xlsFunctionsList {
			if fn.Category == category {
				items = append(items, m(fn.Name, "fx", func() { x.pendingFormula = "=" + fn.Name + "(" }))
			}
		}
		return append(items, sep, m("插入函数…", "fx", func() { x.openFunctions("") }))
	case "名称管理器":
		return []widget.MenuItem{m("名称管理器…", "toc", func() { x.namesOpen = true })}
	case "显示比例":
		var items []widget.MenuItem
		for _, pct := range []int{50, 75, 100, 125, 150, 200} {
			items = append(items, m(fmt.Sprintf("%d%%", pct), "", func() { s.ws.SetZoom(x.doc.ID, pct) }))
		}
		return items
	}
	return nil
}

func (s *Shell) xlsColorMenu(x *xlsDocument, fill bool) []widget.MenuItem {
	var items []widget.MenuItem
	for _, v := range [][2]string{{"自动", ""}, {"黑色", "1F2328"}, {"白色", "FFFFFF"}, {"绿色", "1F9D55"}, {"蓝色", "2B6CF0"}, {"红色", "E5484D"}, {"黄色", "FFC800"}, {"橙色", "E8590C"}, {"紫色", "7C5CFF"}, {"浅绿色", "E9F5EE"}} {
		name, hex := v[0], v[1]
		if fill && hex == "" {
			name = "无填充颜色"
		}
		swatch := xlsColor(hex, s.palette().Panel)
		items = append(items, widget.MenuItem{Label: name, Swatch: &swatch, Run: func() {
			if fill {
				x.colorFill = hex
				xlsToast(x.runCommand("x:fill", ""))
			} else {
				x.colorInk = hex
				xlsToast(x.runCommand("x:color", ""))
			}
		}})
	}
	return items
}

func (s *Shell) xlsConditionMenu(x *xlsDocument) []widget.MenuItem {
	ws, _ := x.current()
	dialog := func(k sheet.CondKind, label string) widget.MenuItem {
		return widget.MenuItem{Label: label, Run: func() { x.openCondition(k, label) }}
	}
	var bars []widget.MenuItem
	for _, item := range [][2]string{{"蓝色", "5B9BD5"}, {"绿色", "63BE7B"}, {"红色", "F8696B"}, {"橙色", "FFB628"}} {
		swatch := xlsColor(item[1], s.palette().XLS)
		bars = append(bars, widget.MenuItem{Label: item[0], Swatch: &swatch, Run: func() {
			xlsToast(x.addCondition(x.conditionRegion(), sheet.CondRule{Kind: sheet.CondDataBar, MaxColor: item[1]}))
		}})
	}
	clears := []widget.MenuItem{
		{Label: "清除所选单元格的规则", Run: func() {
			rng := x.conditionRegion()
			xlsToast(x.mutate(sheet.ClearCondFmt{Sheet: ws.Name(), Rng: &rng}))
		}},
		{Label: "清除整个工作表的规则", Run: func() { xlsToast(x.mutate(sheet.ClearCondFmt{Sheet: ws.Name()})) }},
	}
	return []widget.MenuItem{
		{Label: "突出显示单元格规则", Icon: "cond", Sub: func() []widget.MenuItem {
			return []widget.MenuItem{
				dialog(sheet.CondGreater, "大于…"), dialog(sheet.CondLess, "小于…"), dialog(sheet.CondBetween, "介于…"), dialog(sheet.CondEqual, "等于…"), dialog(sheet.CondTextContains, "文本包含…"), dialog(sheet.CondDuplicate, "重复值"),
			}
		}},
		{Label: "项目选取规则", Icon: "sort", Sub: func() []widget.MenuItem { return []widget.MenuItem{dialog(sheet.CondTop, "前 10 项…")} }},
		{Label: "数据条", Icon: "chart", Sub: func() []widget.MenuItem { return bars }},
		{Label: "色阶", Icon: "fill", Sub: func() []widget.MenuItem {
			return []widget.MenuItem{
				{Label: "绿-黄-红", Run: func() {
					xlsToast(x.addCondition(x.conditionRegion(), sheet.CondRule{Kind: sheet.CondColorScale, MinColor: "F8696B", MidColor: "FFEB84", MaxColor: "63BE7B"}))
				}},
				{Label: "红-黄-绿", Run: func() {
					xlsToast(x.addCondition(x.conditionRegion(), sheet.CondRule{Kind: sheet.CondColorScale, MinColor: "63BE7B", MidColor: "FFEB84", MaxColor: "F8696B"}))
				}},
			}
		}},
		{Separator: true}, dialog(sheet.CondGreater, "新建规则…"),
		{Label: "清除规则", Icon: "clear", Sub: func() []widget.MenuItem { return clears }},
		{Label: "管理规则…", Run: func() { x.conditions.manager = true }},
	}
}

func (x *xlsDocument) tableStyle(dark, light string) error {
	ws, _ := x.current()
	r := x.dataRegion()
	var ops []sheet.Op
	for row := r.Start.Row; row <= r.End.Row; row++ {
		region := xlsRange(row, r.Start.Col, row, r.End.Col)
		fill, ink := "", ""
		bold := row == r.Start.Row && dark != ""
		if bold {
			fill, ink = dark, "FFFFFF"
		} else if (row-r.Start.Row)%2 == 1 {
			fill = light
		}
		ops = append(ops, sheet.SetStyle{Sheet: ws.Name(), Rng: region, Patch: sheet.StylePatch{Fill: xlsPtr(fill), FontColor: xlsPtr(ink), Bold: xlsPtr(bold)}})
	}
	return x.mutate(ops...)
}

func (x *xlsDocument) fillSelected(down bool) error {
	_, v := x.current()
	rng := v.Primary()
	a, b, c, d := rng.Limits()
	var src sheet.Range
	if down {
		y, n := a, c-a
		if n == 0 && a > 0 {
			y, n = a-1, 1
		}
		src = xlsRange(y, b, y, d)
		if n > 0 {
			return x.applyFill(src, sheet.Down, n)
		}
	} else {
		z, n := b, d-b
		if n == 0 && b > 0 {
			z, n = b-1, 1
		}
		src = xlsRange(a, z, c, z)
		if n > 0 {
			return x.applyFill(src, sheet.Right, n)
		}
	}
	return fmt.Errorf("请选择填充区域")
}

func (s *Shell) xlsGridMenu(c *ui.Context, x *xlsDocument, at geom.Point) {
	items := []widget.MenuItem{
		{Label: "剪切", Icon: "cut", Shortcut: "⌘X", Run: func() { s.copyXLS(c, x, true) }},
		{Label: "复制", Icon: "copy", Shortcut: "⌘C", Run: func() { s.copyXLS(c, x, false) }},
		{Label: "粘贴", Icon: "paste", Shortcut: "⌘V", Run: func() { s.pasteXLS(c, x, false) }},
		{Label: "选择性粘贴…", Run: func() { s.pasteXLS(c, x, true) }}, {Separator: true},
		{Label: "插入", Icon: "insrow", Sub: func() []widget.MenuItem { return s.xlsMenu(c, x, "插入") }},
		{Label: "删除", Icon: "delrow", Sub: func() []widget.MenuItem { return s.xlsMenu(c, x, "删除") }},
		{Label: "清除内容", Run: func() { xlsToast(x.deleteValues()) }},
		{Label: "设置单元格格式…", Icon: "grid", Run: func() { x.openFormat(0) }},
	}
	widget.OpenMenu(c, "xls-grid-menu", items, at)
}

func (s *Shell) drawXLSNames(c *ui.Context, x *xlsDocument) {
	if !x.namesOpen {
		return
	}
	widget.Dialog(c, &widget.DialogSpec{Title: "名称管理器", Width: 500, Centered: true, NoCancel: true, OK: "关闭",
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				names := x.book.DefinedNames()
				if len(names) == 0 {
					label(c, "此工作簿没有定义的名称", 13, s.palette().Ink3)
				}
				for _, name := range names {
					ui.Row(c, func() {
						label(c, name.Name, 13, s.palette().Ink).Layout(layout.W(160))
						label(c, name.Ref, 12, s.palette().Ink2).Ellipsis().Layout(layout.MinW(0), layout.Grow(1))
					}, layout.Gap(8), layout.H(27))
				}
			}, layout.Pad(16), layout.Gap(6))
		},
	}, &x.namesOpen)
}
