package shell

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/paint"

	"gooffice/internal/core/sheet"
	"gooffice/internal/ui/widget"
)

func xlsPtr[T any](value T) *T { return &value }

var xlsFormatNames = []string{"常规", "数值", "货币", "会计专用", "百分比", "科学记数", "日期", "文本"}
var xlsFormatCodes = []string{"General", "#,##0.00", "¥#,##0.00", "¥ #,##0.00", "0.0%", "0.00E+00", "yyyy/m/d", "@"}
var xlsFontNames = []string{"微软雅黑", "宋体", "等线", "黑体", "楷体", "Arial", "Times New Roman"}

type xlsCellDialog struct {
	open    bool
	tab     int
	style   sheet.Style
	size    string
	preview string
}

func (x *xlsDocument) activeStyle() sheet.Style {
	ws, v := x.current()
	at := v.Active()
	return x.book.Style(ws.Cell(at.Row, at.Col).StyleID)
}

func (x *xlsDocument) applyStyle(patch sheet.StylePatch) error {
	ws, v := x.current()
	var ops []sheet.Op
	names := []string{ws.Name()}
	if x.groupSheets {
		names = x.sheetNames()
	}
	for _, region := range v.Ranges() {
		t, l, b, r := region.Limits()
		if int64(b-t+1)*int64(r-l+1) > 2_000_000 {
			rows, cols := ws.Bounds()
			region = xlsRange(t, l, max(t, min(b, rows-1)), max(l, min(r, cols-1)))
		}
		for _, name := range names {
			if x.book.Sheet(name).Protected() {
				return fmt.Errorf("工作表“%s”已保护，无法设置单元格格式", name)
			}
			ops = append(ops, sheet.SetStyle{Sheet: name, Rng: region, Patch: patch})
		}
	}
	return x.mutate(ops...)
}

func xlsFullStyle(s sheet.Style) sheet.StylePatch {
	return sheet.StylePatch{
		FontName: &s.Font.Name, FontSize: &s.Font.Size, Bold: &s.Font.Bold, Italic: &s.Font.Italic,
		Underline: &s.Font.Underline, Strike: &s.Font.Strike, FontColor: &s.Font.Color,
		Fill: &s.Fill, Border: &s.Border, Wrap: &s.Wrap, HAlign: &s.HAlign, VAlign: &s.VAlign,
		NumFmt: &s.NumFmt, Indent: &s.Indent, Locked: &s.Locked, FormulaHidden: &s.FormulaHidden,
	}
}

func (x *xlsDocument) armPainter() {
	style := x.activeStyle()
	x.painter = &style
}

func (x *xlsDocument) applyPainter() error {
	if x.painter == nil {
		return nil
	}
	style := *x.painter
	x.painter = nil
	return x.applyStyle(xlsFullStyle(style))
}

func (x *xlsDocument) openFormat(tab int) {
	style := x.activeStyle()
	if style.Font.Name == "" || style.Font.Name == "Calibri" {
		style.Font.Name = "微软雅黑"
	}
	if style.Font.Size <= 0 {
		style.Font.Size = 11
	}
	ws, v := x.current()
	at := v.Active()
	x.format = xlsCellDialog{
		open: true, tab: max(0, min(5, tab)), style: style,
		size:    strconv.FormatFloat(style.Font.Size, 'f', -1, 64),
		preview: sheetCellPreview(ws, at, style.NumFmt),
	}
}

func sheetCellPreview(ws *sheet.Sheet, at sheet.Ref, format string) string {
	return xlsDisplay(ws.Cell(at.Row, at.Col).Value, format)
}

func (x *xlsDocument) applyCellFormat() error {
	value, err := strconv.ParseFloat(x.format.size, 64)
	if err != nil || value < 1 || value > 409 {
		return fmt.Errorf("请输入有效字号")
	}
	x.format.style.Font.Size = value
	return x.applyStyle(xlsFullStyle(x.format.style))
}

func (s *Shell) drawXLSFormat(c *ui.Context, x *xlsDocument) {
	d := &x.format
	if !d.open {
		return
	}
	st := &d.style
	p := s.palette()
	widget.Dialog(c, &widget.DialogSpec{
		Title: "单元格格式", Width: 560, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Row(c, func() {
				for i, name := range []string{"数字", "对齐", "字体", "边框", "图案", "保护"} {
					color := p.Ink2
					if i == d.tab {
						color = p.XLS
					}
					box := ui.Row(c, func() { label(c, name, 12.8, color) }, layout.H(46), layout.PadVH(0, 13), layout.Middle()).Semantics(a11y.RoleTab, name)
					if i == d.tab {
						box.A11yState(a11y.Selected).PaintOver(func(l *paint.List, r geom.Rect) { l.Fill(geom.R(r.X, r.Bottom()-2, r.W, 2), geom.Rad(0), p.XLS) })
					}
					if box.Focusable(input.CursorPointer).Clicked {
						d.tab = i
						c.Invalidate()
					}
				}
			}, layout.Padding(geom.Insets{Left: 12})).PaintOver(func(l *paint.List, r geom.Rect) { l.Fill(geom.R(r.X, r.Bottom()-1, r.W, 1), geom.Rad(0), p.Line) })
			ui.Column(c, func() {
				switch d.tab {
				case 0:
					s.drawXLSNumbers(c, x)
				case 1:
					s.xlsField(c, "水平对齐", &st.HAlign, xlsOptions([]string{"常规", "左对齐", "居中", "右对齐"}, []string{"general", "left", "center", "right"}))
					s.xlsField(c, "垂直对齐", &st.VAlign, xlsOptions([]string{"靠上", "居中", "靠下"}, []string{"top", "center", "bottom"}))
					ui.Checkbox(c, "自动换行", &st.Wrap)
				case 2:
					s.xlsField(c, "字体", &st.Font.Name, ui.Opts(xlsFontNames...))
					s.xlsField(c, "字号", &d.size, ui.Opts("8", "9", "10", "11", "12", "14", "16", "18", "20", "24", "28", "36"))
					ui.Row(c, func() {
						ui.Checkbox(c, "加粗", &st.Font.Bold)
						ui.Checkbox(c, "倾斜", &st.Font.Italic)
						ui.Checkbox(c, "删除线", &st.Font.Strike)
					}, layout.Gap(14))
					s.xlsField(c, "下划线", &st.Font.Underline, xlsOptions([]string{"无", "单下划线", "双下划线"}, []string{"", "single", "double"}))
					s.xlsField(c, "颜色", &st.Font.Color, nil)
				case 3:
					for i, field := range []string{"左框线", "右框线", "上框线", "下框线"} {
						checked := st.Border[i].Style > 0
						if ui.Checkbox(c, field, &checked).Changed() {
							st.Border[i] = sheet.BorderSide{}
							if checked {
								st.Border[i] = sheet.BorderSide{Style: 1, Color: "1F2328"}
							}
						}
					}
				case 4:
					s.xlsField(c, "填充颜色", &st.Fill, nil)
					ui.Div(c, layout.H(53)).Bg(xlsColor(st.Fill, p.Panel2)).Border(1, p.Line).Radius(5)
				case 5:
					ui.Checkbox(c, "锁定", &st.Locked)
					ui.Checkbox(c, "隐藏公式", &st.FormulaHidden)
				}
			}, layout.Pad(16), layout.MinH(210), layout.Gap(9))
		},
		OnOK: func() bool {
			err := x.applyCellFormat()
			xlsToast(err)
			return err == nil
		},
	}, &d.open)
}

func (s *Shell) drawXLSNumbers(c *ui.Context, x *xlsDocument) {
	d := &x.format
	st := &d.style
	p := s.palette()
	names := []int{0, 1, 2, 3, 6, 4, 5, 7}
	cat := 0
	for i, code := range xlsFormatCodes {
		if code == st.NumFmt {
			cat = i
			break
		}
	}
	if cat == 0 {
		switch {
		case strings.Contains(st.NumFmt, "%"):
			cat = 4
		case strings.Contains(st.NumFmt, "E+"):
			cat = 5
		case strings.Contains(st.NumFmt, "¥"):
			cat = 2
		case strings.Contains(st.NumFmt, "#") || strings.Contains(st.NumFmt, "0"):
			cat = 1
		}
	}
	desc := []string{
		"常规单元格格式不包含任何特定的数字格式。",
		"数值格式用于一般数字的表示。",
		"货币格式用于表示一般货币数值。",
		"会计格式可对一列数值进行货币符号和小数点对齐。",
		"把单元格中数值乘以 100，并以百分数形式显示。",
		"以科学记数法显示数字。",
		"日期格式把日期序列数显示为日期。",
		"文本格式中，数字作为文本处理，显示的内容与输入的完全一致。",
	}
	ui.Row(c, func() {
		ui.Column(c, func() {
			s.xlsDialogSection(c, "分类")
			ui.Column(c, func() {
				for _, i := range names {
					ink := p.Ink
					if i == cat {
						ink = p.XLS
					}
					box := ui.Row(c, func() { label(c, xlsFormatNames[i], 12.8, ink) }, layout.H(28), layout.PadVH(0, 8), layout.Middle()).Radius(4)
					if i == cat {
						box.Bg(p.KindSoft(x.doc.Kind)).A11yState(a11y.Selected)
					}
					if buttonHit(c, box, xlsFormatNames[i], false, p.Hover).Clicked {
						st.NumFmt = xlsFormatCodes[i]
						c.Invalidate()
					}
				}
			}, layout.Pad(3)).Border(1, p.Line).Radius(5)
		}, layout.W(150), layout.Shrink(0), layout.Gap(4))
		ui.Column(c, func() {
			ws, v := x.current()
			d.preview = sheetCellPreview(ws, v.Active(), st.NumFmt)
			s.xlsDialogSection(c, "示例")
			ui.Row(c, func() { label(c, d.preview, 13, p.Ink).FontFamily("monospace") }, layout.H(36), layout.PadVH(0, 10), layout.Middle()).Bg(p.Panel2).Border(1, p.Line).Radius(6)
			if cat >= 1 && cat <= 5 {
				ui.Row(c, func() {
					label(c, "小数位数", 12.8, p.Ink2).Layout(layout.Grow(1))
					if s.xlsDialogButton(c, "−", false, false) {
						st.NumFmt = xlsChangeDecimals(st.NumFmt, -1)
					}
					if s.xlsDialogButton(c, "＋", false, false) {
						st.NumFmt = xlsChangeDecimals(st.NumFmt, 1)
					}
				}, layout.Middle(), layout.Gap(5))
			}
			ui.Text(c, desc[cat]).Size(12).Color(p.Ink3)
		}, layout.Grow(1), layout.MinW(0), layout.Gap(5), layout.Stretch())
	}, layout.Gap(16))
}
func (s *Shell) xlsField(c *ui.Context, title string, value *string, choices []ui.Option) {
	ui.Row(c, func() {
		label(c, title, 12.8, s.palette().Ink2).Layout(layout.W(85), layout.Shrink(0))
		if len(choices) > 0 {
			ui.Select(c, value, choices).Layout(layout.Grow(1), layout.MinW(0))
		} else {
			ui.Input(c, value).A11yLabel(title).Layout(layout.Grow(1), layout.MinW(0))
		}
	}, layout.Gap(8), layout.Middle())
}

func xlsOptions(labels, values []string) []ui.Option {
	out := make([]ui.Option, len(labels))
	for i, label := range labels {
		out[i] = ui.Option{Label: label, Value: values[i]}
	}
	return out
}

func xlsNumFormat(label string) string {
	for i, name := range xlsFormatNames {
		if label == name {
			return xlsFormatCodes[i]
		}
	}
	return map[string]string{"cur": "¥#,##0.00", "pct": "0.0%", "num": "#,##0", "": "General"}[label]
}

func xlsChangeDecimals(code string, delta int) string {
	if code == "" || code == "General" || code == "@" {
		code = "0"
	}
	head, rest, dotted := strings.Cut(code, ".")
	if !dotted {
		if delta < 0 {
			return code
		}
		suffix := strings.TrimLeft(code, "#0,")
		return strings.TrimSuffix(code, suffix) + ".0" + suffix
	}
	decimals := len(rest) - len(strings.TrimLeft(rest, "0"))
	suffix := rest[decimals:]
	decimals = max(0, min(15, decimals+delta))
	if decimals == 0 {
		return head + suffix
	}
	return head + "." + strings.Repeat("0", decimals) + suffix
}
