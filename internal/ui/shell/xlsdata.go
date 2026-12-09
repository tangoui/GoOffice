package shell

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/xuri/excelize/v2"

	"gooffice/internal/core/sheet"
	"gooffice/internal/ui/widget"
)

func xlsCellText(v sheet.Value) string { return xlsDisplay(v, "@") }

// dataRegion finds the block containing the active cell. An explicit
// selection takes precedence over the surrounding data.
func (x *xlsDocument) dataRegion() sheet.Range {
	ws, v := x.current()
	rng := v.Primary()
	if rng.Start != rng.End {
		return rng
	}
	row, col := rng.Start.Row, rng.Start.Col
	top, left, bottom, right := row, col, row, col
	has := func(r, c int) bool {
		cell := ws.Cell(r, c)
		return cell.Value.Kind != sheet.Empty || cell.Formula != ""
	}
	for left > 0 && has(row, left-1) {
		left--
	}
	for right+1 < sheet.MaxCols && has(row, right+1) {
		right++
	}
	hasRow := func(row int) bool {
		for c := left; c <= right; c++ {
			if has(row, c) {
				return true
			}
		}
		return false
	}
	for top > 0 && hasRow(top-1) {
		top--
	}
	for bottom+1 < sheet.MaxRows && hasRow(bottom+1) {
		bottom++
	}
	// A merged title above headers is outside the tabular region.
	for _, m := range ws.Merges() {
		if m.Start.Row == top && m.End.Col > m.Start.Col && top < bottom {
			top = min(bottom, m.End.Row+1)
		}
	}
	return xlsRange(top, left, bottom, right)
}

func intersectsXLS(a, b sheet.Range) bool {
	at, al, ab, ar := a.Limits()
	bt, bl, bb, br := b.Limits()
	return at <= bb && ab >= bt && al <= br && ar >= bl
}

func (x *xlsDocument) sortRegion(region sheet.Range, header bool, keys []sheet.SortKey) error {
	ws, _ := x.current()
	for _, m := range ws.Merges() {
		if intersectsXLS(region, m) {
			return fmt.Errorf("此操作要求合并单元格大小相同")
		}
	}
	if err := x.mutate(sheet.SortOp{Sheet: ws.Name(), Rng: region, HasHeader: header, Keys: keys}); err != nil {
		return err
	}
	x.recalc(nil)
	return nil
}

type xlsSortDialog struct {
	open, header bool
	region       sheet.Range
	levels       []xlsSortLevel
}

type xlsSortLevel struct{ column, basis, order string }

func (x *xlsDocument) openSort() {
	rng := x.dataRegion()
	col, _ := excelize.ColumnNumberToName(rng.Start.Col + 1)
	x.sort = xlsSortDialog{open: true, header: true, region: rng, levels: []xlsSortLevel{{col, "数值", "降序"}}}
}

func (s *Shell) drawXLSSort(c *ui.Context, x *xlsDocument) {
	d := &x.sort
	if !d.open {
		return
	}
	ws, _ := x.current()
	p := s.palette()
	widget.Dialog(c, &widget.DialogSpec{
		Title: "排序", Width: 520, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				ui.Row(c, func() {
					if s.xlsDialogButton(c, "＋ 添加条件", false, len(d.levels) >= 8) {
						d.levels = append(d.levels, d.levels[len(d.levels)-1])
					}
					if s.xlsDialogButton(c, "删除条件", false, len(d.levels) == 1) {
						d.levels = d.levels[:len(d.levels)-1]
					}
					ui.Div(c, layout.Grow(1))
					ui.Checkbox(c, "数据包含标题", &d.header)
				}, layout.Middle(), layout.Gap(10))
				options := make([]ui.Option, 0, d.region.End.Col-d.region.Start.Col+1)
				for i := d.region.Start.Col; i <= d.region.End.Col; i++ {
					col, _ := excelize.ColumnNumberToName(i + 1)
					name := "列 " + col
					if title := xlsCellText(ws.Cell(d.region.Start.Row, i).Value); d.header && title != "" {
						name = title
					}
					options = append(options, ui.Option{Label: name, Value: col})
				}
				ui.Column(c, func() {
					ui.Row(c, func() {
						label(c, "列", 11.5, p.Ink3).Layout(layout.W(80))
						label(c, "关键字", 11.5, p.Ink3).Layout(layout.MinW(0), layout.Grow(1))
						label(c, "排序依据", 11.5, p.Ink3).Layout(layout.W(110))
						label(c, "次序", 11.5, p.Ink3).Layout(layout.W(110))
					}, layout.H(32), layout.Middle(), layout.PadVH(0, 10), layout.Gap(8)).Bg(p.Panel2)
					for i := range d.levels {
						level := &d.levels[i]
						ui.Key(c, i, func() {
							ui.Row(c, func() {
								title := "次要关键字"
								if i == 0 {
									title = "主要关键字"
								}
								label(c, title, 12, p.Ink).Layout(layout.W(80))
								ui.Select(c, &level.column, options).Size(ui.Small).Layout(layout.Grow(1), layout.MinW(0))
								ui.Select(c, &level.basis, ui.Opts("数值", "单元格颜色", "字体颜色")).Size(ui.Small).Layout(layout.W(110))
								ui.Select(c, &level.order, ui.Opts("降序", "升序")).Size(ui.Small).Layout(layout.W(110))
							}, layout.Gap(8), layout.Middle(), layout.H(44), layout.PadVH(0, 10))
						})
					}
				}).Radius(6).Border(1, p.Line).Clip()
			}, layout.Pad(16), layout.Gap(12))
		},
		OnOK: func() bool {
			keys := make([]sheet.SortKey, 0, len(d.levels))
			for _, l := range d.levels {
				col, _ := excelize.ColumnNameToNumber(l.column)
				by := map[string]sheet.SortBy{"单元格颜色": sheet.SortByFill, "字体颜色": sheet.SortByFontColor}[l.basis]
				keys = append(keys, sheet.SortKey{Col: col - 1, Desc: l.order == "降序", By: by})
			}
			err := x.sortRegion(d.region, d.header, keys)
			xlsToast(err)
			return err == nil
		},
	}, &d.open)
}

type xlsFilterPane struct {
	open       bool
	column     int
	anchor     ui.ID
	point      geom.Point
	query      string
	checked    map[string]bool
	numeric    string
	first, end string
	numberOpen bool
}

type xlsFilterChoice struct {
	label string
	count int
}

func (x *xlsDocument) toggleFilter() error {
	ws, _ := x.current()
	if _, ok := ws.FilterRange(); ok {
		x.filter.open = false
		return x.mutate(sheet.ClearFilter{Sheet: ws.Name()})
	}
	rng := x.dataRegion()
	if rng.Start.Row == rng.End.Row {
		return fmt.Errorf("先点一下数据区域里的单元格")
	}
	return x.mutate(sheet.SetFilter{Sheet: ws.Name(), Rng: rng, Col: rng.Start.Col})
}

func (x *xlsDocument) setFilter(col int, allowed []string) error {
	ws, _ := x.current()
	rng, ok := ws.FilterRange()
	if !ok {
		return fmt.Errorf("没有筛选区域")
	}
	return x.mutate(sheet.SetFilter{Sheet: ws.Name(), Rng: rng, Col: col, Allowed: allowed})
}

func (x *xlsDocument) filterChoices(col int, query string) []xlsFilterChoice {
	ws, _ := x.current()
	rng, _ := ws.FilterRange()
	query = strings.ToLower(strings.TrimSpace(query))
	counts := make(map[string]int)
	var order []string
	for r := rng.Start.Row + 1; r <= rng.End.Row; r++ {
		value := xlsCellText(ws.Cell(r, col).Value)
		if !strings.Contains(strings.ToLower(value), query) {
			continue
		}
		if counts[value] == 0 {
			order = append(order, value)
		}
		counts[value]++
	}
	out := make([]xlsFilterChoice, 0, len(order))
	for _, label := range order {
		out = append(out, xlsFilterChoice{label, counts[label]})
	}
	return out
}

func (x *xlsDocument) openFilter(col int, at geom.Point) {
	ws, _ := x.current()
	pane := xlsFilterPane{open: true, column: col, point: at, anchor: x.gridID, checked: make(map[string]bool)}
	for _, item := range x.filterChoices(col, "") {
		pane.checked[item.label] = ws.FilterAllows(col, item.label)
	}
	x.filter = pane
}

func (s *Shell) drawXLSFilter(c *ui.Context, x *xlsDocument) {
	d := &x.filter
	ws, _ := x.current()
	if d.open {
		p := s.palette()
		panel := ui.Overlay(c, ui.OverlayOptions{
			Anchor: d.anchor, AnchorRect: geom.R(d.point.X, d.point.Y, 1, 1), Place: ui.BottomStart,
		}, func() {
			ui.Column(c, func() {
				ui.Row(c, func() {
					for _, name := range []string{"升序", "降序"} {
						if s.xlsDialogButton(c, name, false, false) {
							rng, _ := ws.FilterRange()
							xlsToast(x.sortRegion(rng, true, []sheet.SortKey{{Col: d.column, Desc: name == "降序"}}))
							d.open = false
						}
					}
				}, layout.Gap(6))
				filterType := "数字筛选"
				for _, item := range x.filterChoices(d.column, "") {
					if _, err := strconv.ParseFloat(item.label, 64); item.label != "" && err != nil {
						filterType = "文本筛选"
						break
					}
				}
				if s.xlsDialogButton(c, filterType, false, false) {
					d.numeric = "大于"
					if filterType == "文本筛选" {
						d.numeric = "包含"
					}
					d.open, d.numberOpen = false, true
				}
				if ws.FilteredColumn(d.column) && s.xlsDialogButton(c, "清除筛选", false, false) {
					xlsToast(x.setFilter(d.column, nil))
					d.open = false
				}
				ui.Input(c, &d.query).Size(ui.Small).Placeholder("搜索").A11yLabel("搜索").Layout(layout.W(226))
				choices := x.filterChoices(d.column, d.query)
				ui.Scroll(c, func() {
					selected := true
					for _, req := range choices {
						selected = selected && d.checked[req.label]
					}
					if ui.Checkbox(c, "（全选）", &selected).Changed() {
						for _, req := range choices {
							d.checked[req.label] = selected
						}
					}
					for _, req := range choices {
						ui.Key(c, req.label, func() {
							title, checked := req.label, d.checked[req.label]
							if title == "" {
								title = "（空白）"
							}
							ui.Row(c, func() {
								if ui.Checkbox(c, title, &checked).Changed() {
									d.checked[req.label] = checked
								}
								ui.Div(c, layout.Grow(1))
								label(c, strconv.Itoa(req.count), 11, p.Ink3)
							}, layout.H(24), layout.Middle())
						})
					}
				}, layout.W(226), layout.H(min(190, 27+float32(len(choices))*24)), layout.Pad(4)).Border(1, p.Line).Radius(5)
				ui.Row(c, func() {
					ui.Div(c, layout.Grow(1))
					if s.xlsDialogButton(c, "取消", false, false) {
						d.open = false
					}
					if s.xlsDialogButton(c, "确定", true, false) {
						allowed := make([]string, 0, len(d.checked))
						for value, ok := range d.checked {
							if ok {
								allowed = append(allowed, value)
							}
						}
						if len(allowed) == len(d.checked) {
							allowed = nil
						}
						xlsToast(x.setFilter(d.column, allowed))
						d.open = false
					}
				}, layout.Gap(6))
			}, layout.Gap(6))
		}, layout.Pad(8), layout.W(244)).Bg(p.Panel).Radius(6).Border(1, p.Line).Shadow(paperShadow()).
			Semantics(a11y.RoleDialog, "筛选")
		if panel.Rect().W > 0 && c.PointerDownOutside(panel.Rect()) || c.EscapeAt(panel.ID()) {
			d.open = false
		}
	}
	if d.numberOpen {
		widget.Dialog(c, &widget.DialogSpec{
			Title: "自定义自动筛选", Width: 400, Centered: true,
			Body: func(c *ui.Context, _ int) {
				ui.Column(c, func() {
					s.xlsField(c, "条件", &d.numeric, ui.Opts("大于", "小于", "介于", "前 10 项", "高于平均值", "低于平均值", "包含", "开头是", "结尾是"))
					s.xlsField(c, "值", &d.first, nil)
					if d.numeric == "介于" {
						s.xlsField(c, "且小于或等于", &d.end, nil)
					}
				}, layout.Pad(16), layout.Gap(8))
			},
			OnOK: func() bool {
				err := x.applyNumericFilter()
				xlsToast(err)
				return err == nil
			},
		}, &d.numberOpen)
	}
}

func (x *xlsDocument) applyNumericFilter() error {
	d := x.filter
	choices := x.filterChoices(d.column, "")
	first, firstErr := strconv.ParseFloat(d.first, 64)
	last, lastErr := strconv.ParseFloat(d.end, 64)
	var total float64
	var numbers []float64
	for _, choice := range choices {
		if value, err := strconv.ParseFloat(choice.label, 64); err == nil {
			total += value * float64(choice.count)
			for range choice.count {
				numbers = append(numbers, value)
			}
		}
	}
	switch d.numeric {
	case "大于", "小于", "介于":
		if firstErr != nil || d.numeric == "介于" && lastErr != nil {
			return fmt.Errorf("请输入有效的筛选值")
		}
	case "前 10 项":
		if len(numbers) == 0 {
			return fmt.Errorf("该列没有数字")
		}
		if firstErr != nil {
			first = 10
		}
		slices.Sort(numbers)
		first = numbers[len(numbers)-max(1, min(len(numbers), int(first)))]
	case "高于平均值", "低于平均值":
		if len(numbers) == 0 {
			return fmt.Errorf("该列没有数字")
		}
		first = total / float64(len(numbers))
	}
	allowed := make([]string, 0, len(choices))
	for _, choice := range choices {
		value, err := strconv.ParseFloat(choice.label, 64)
		q, t := strings.ToLower(d.first), strings.ToLower(choice.label)
		match := false
		switch d.numeric {
		case "大于", "高于平均值":
			match = err == nil && value > first
		case "小于", "低于平均值":
			match = err == nil && value < first
		case "介于":
			match = err == nil && value >= first && value <= last
		case "前 10 项":
			match = err == nil && value >= first
		case "包含":
			match = strings.Contains(t, q)
		case "开头是":
			match = strings.HasPrefix(t, q)
		case "结尾是":
			match = strings.HasSuffix(t, q)
		}
		if match {
			allowed = append(allowed, choice.label)
		}
	}
	return x.setFilter(d.column, allowed)
}

func xlsFilterPress(e input.Pointer, bounds geom.Rect, g geom.Rect) bool {
	return e.Kind == input.Press && e.Button == input.ButtonLeft && g.Offset(bounds.X, bounds.Y).Contains(e.Pos)
}
