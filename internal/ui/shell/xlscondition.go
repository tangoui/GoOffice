package shell

import (
	"fmt"
	"strconv"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"gooffice/internal/core/sheet"
	"gooffice/internal/ui/widget"
)

type xlsConditions struct {
	open, manager               bool
	kind                        sheet.CondKind
	title, first, second, style string
}

var xlsCondPresets = []struct{ label, fill, ink string }{
	{"浅红填充色深红色文本", "FFC7CE", "9C0006"},
	{"黄填充色深黄色文本", "FFEB9C", "9C5700"},
	{"绿填充色深绿色文本", "C6EFCE", "006100"},
	{"浅红色填充", "FFC7CE", ""},
	{"红色文本", "", "C00000"},
	{"红色边框", "", ""},
}

func (x *xlsDocument) addCondition(r sheet.Range, rule sheet.CondRule) error {
	ws, _ := x.current()
	return x.mutate(sheet.AddCondFmt{Sheet: ws.Name(), Rng: r, Rule: rule})
}

func (x *xlsDocument) conditionRegion() sheet.Range {
	_, v := x.current()
	r := v.Primary()
	if r.Start == r.End {
		data := x.dataRegion()
		if data.End.Row > data.Start.Row {
			top := data.Start.Row
			ws, _ := x.current()
			if ws.Cell(top, r.Start.Col).Value.Kind == sheet.String {
				top++
			}
			r = xlsRange(top, r.Start.Col, data.End.Row, r.Start.Col)
		}
	}
	return r
}

func (x *xlsDocument) styleAt(ws *sheet.Sheet, row, col int, cell sheet.Cell) (sheet.Style, *sheet.Bar) {
	st := sheet.Style{}
	if cell.StyleID != 0 {
		st = x.book.Style(cell.StyleID)
	}
	if !ws.HasConditions() {
		return st, nil
	}
	patch, bar, ok := ws.CondStyle(row, col)
	if ok {
		if patch.Fill != nil {
			st.Fill = *patch.Fill
		}
		if patch.FontColor != nil {
			st.Font.Color = *patch.FontColor
		}
		if patch.Border != nil {
			st.Border = *patch.Border
		}
		if patch.Bold != nil {
			st.Font.Bold = *patch.Bold
		}
		if patch.Italic != nil {
			st.Font.Italic = *patch.Italic
		}
	}
	return st, bar
}

func (x *xlsDocument) openCondition(kind sheet.CondKind, title string) {
	d := xlsConditions{open: true, kind: kind, title: title, first: "0", second: "1", style: xlsCondPresets[0].label}
	if kind == sheet.CondTop || kind == sheet.CondBottom {
		d.first = "10"
	}
	if kind == sheet.CondTextContains {
		d.first = ""
	}
	x.conditions = d
}

func (s *Shell) drawXLSConditions(c *ui.Context, x *xlsDocument) {
	d := &x.conditions
	p := s.palette()
	if d.open {
		widget.Dialog(c, &widget.DialogSpec{
			Title: d.title, Width: 440, Centered: true,
			Body: func(c *ui.Context, _ int) {
				ui.Column(c, func() {
					label(c, "为符合条件的单元格设置格式", 13, p.Ink2)
					field := "值"
					if d.kind == sheet.CondTop || d.kind == sheet.CondBottom {
						field = "项数"
					}
					s.xlsField(c, field, &d.first, nil)
					if d.kind == sheet.CondBetween {
						s.xlsField(c, "最大值", &d.second, nil)
					}
					options := make([]string, len(xlsCondPresets))
					for i, preset := range xlsCondPresets {
						options[i] = preset.label
					}
					s.xlsField(c, "设置为", &d.style, ui.Opts(options...))
				}, layout.Pad(16), layout.Gap(9))
			},
			OnOK: func() bool {
				err := x.applyConditionDialog()
				xlsToast(err)
				return err == nil
			},
		}, &d.open)
	}
	if d.manager {
		ws, _ := x.current()
		widget.Dialog(c, &widget.DialogSpec{
			Title: "条件格式规则管理器", Width: 560, Centered: true, NoCancel: true, OK: "关闭",
			Body: func(c *ui.Context, _ int) {
				ui.Column(c, func() {
					if s.xlsDialogButton(c, "＋ 新建规则", false, false) {
						x.openCondition(sheet.CondGreater, "新建格式规则")
					}
					s.xlsDialogSection(c, "规则（按顺序应用）")
					rules := ws.ConditionalRanges()
					if len(rules) == 0 {
						label(c, "本工作表还没有条件格式规则", 12.5, p.Ink3)
					}
					for _, r := range rules {
						ui.Row(c, func() {
							name := sheet.FormatRef(r.Start) + ":" + sheet.FormatRef(r.End)
							label(c, name, 13, p.Ink).FontFamily("monospace").Layout(layout.Grow(1))
							if s.xlsDialogButton(c, "删除", false, false) {
								xlsToast(x.mutate(sheet.ClearCondFmt{Sheet: ws.Name(), Rng: &r}))
							}
						}, layout.Middle(), layout.Gap(8))
					}
				}, layout.Pad(16), layout.Gap(8))
			},
		}, &d.manager)
	}
}

func (x *xlsDocument) applyConditionDialog() error {
	d := x.conditions
	rule := sheet.CondRule{Kind: d.kind}
	switch d.kind {
	case sheet.CondTextContains:
		rule.First = sheet.Value{Kind: sheet.String, Str: d.first}
	case sheet.CondDuplicate:
	case sheet.CondTop, sheet.CondBottom:
		p, err := strconv.Atoi(d.first)
		if err != nil || p <= 0 {
			return fmt.Errorf("请输入有效的项数")
		}
		rule.N = p
	default:
		first, err := strconv.ParseFloat(d.first, 64)
		if err != nil {
			return fmt.Errorf("请输入有效的值")
		}
		rule.First = sheet.Value{Kind: sheet.Number, Num: first}
		if d.kind == sheet.CondBetween {
			second, err := strconv.ParseFloat(d.second, 64)
			if err != nil || first > second {
				return fmt.Errorf("请输入有效的最大值")
			}
			rule.Second = sheet.Value{Kind: sheet.Number, Num: second}
		}
	}
	for _, preset := range xlsCondPresets {
		if preset.label != d.style {
			continue
		}
		if preset.fill != "" {
			rule.Style.Fill = &preset.fill
		}
		if preset.ink != "" {
			rule.Style.FontColor = &preset.ink
		}
		if preset.label == "红色边框" {
			edge := sheet.BorderSide{Style: 1, Color: "C00000"}
			rule.Style.Border = xlsPtr([4]sheet.BorderSide{edge, edge, edge, edge})
		}
		break
	}
	return x.addCondition(x.conditionRegion(), rule)
}
