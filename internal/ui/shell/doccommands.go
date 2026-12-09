package shell

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/geom"
	uilayout "github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/text"

	"gooffice/internal/core/fontfallback"
	"gooffice/internal/core/ooxml/docx"
	"gooffice/internal/ui/command"
	"gooffice/internal/ui/layout"
	"gooffice/internal/ui/ribbon"
	"gooffice/internal/ui/widget"
)

type wordFormatDialog struct {
	fontOpen, paraOpen, countOpen                 bool
	font                                          docx.RunProps
	fontSize, fontShape, fontUnder, fontSpacing   string
	para                                          docx.ParaProps
	left, right, first, before, after, line, tabs string
	align, rule, outline                          string
	widow                                         bool
}

var wordFonts = []struct{ label, east, latin string }{
	{"宋体", "SimSun", "Times New Roman"}, {"微软雅黑", "Microsoft YaHei", "Arial"},
	{"黑体", "SimHei", "Arial"}, {"楷体", "KaiTi", "Times New Roman"}, {"仿宋", "FangSong", "Times New Roman"},
	{"等线", "DengXian", "Arial"}, {"Arial", "Arial", "Arial"}, {"Times New Roman", "Times New Roman", "Times New Roman"},
}

var wordSizes = []struct {
	name       string
	halfPoints int
}{
	{"初号", 84}, {"小初", 72}, {"一号", 52}, {"小一", 48}, {"二号", 44}, {"小二", 36},
	{"三号", 32}, {"小三", 30}, {"四号", 28}, {"小四", 24}, {"五号", 21}, {"小五", 18},
}

var wordAlign = []string{"left", "center", "right", "both"}
var wordAlignLabels = []string{"左对齐", "居中对齐", "右对齐", "两端对齐"}
var wordUnderline = []string{"none", "single", "double", "thick", "dotted", "wave"}
var wordUnderlineLabels = []string{"无", "单线", "双线", "粗线", "点线", "波浪线"}

var wordStyleOptions = []struct{ label, value, id string }{
	{"正文", "p", "Normal"}, {"标题 1", "h2", "Heading1"}, {"标题 2", "h3", "Heading2"},
	{"标题 3", "h4", "Heading3"}, {"引用", "blockquote", "Quote"},
}

var wordFormatCommands = map[string]string{
	"d:border":              "页面边框",
	"exec:increaseFontSize": "增大字号", "exec:decreaseFontSize": "减小字号", "exec:removeFormat": "清除格式",
	"exec:bold": "加粗", "exec:italic": "倾斜", "exec:underline": "下划线", "exec:strikeThrough": "删除线",
	"exec:superscript": "上标", "exec:subscript": "下标", "exec:insertUnorderedList": "项目符号",
	"exec:insertOrderedList": "编号", "exec:outdent": "减少缩进", "exec:indent": "增加缩进",
	"exec:justifyLeft": "左对齐", "exec:justifyCenter": "居中", "exec:justifyRight": "右对齐", "exec:justifyFull": "两端对齐",
	"d:font": "字体", "d:size": "字号", "d:fontdlg": "字体…", "d:para": "段落…",
	"d:fcolor": "字体颜色", "d:hilite": "突出显示", "d:count": "字数统计", "brush": "格式刷",
}

func (s *Shell) registerWordFormat(add func(command.Command)) {
	keys := make([]string, 0, len(wordFormatCommands))
	for key := range wordFormatCommands {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, key := range keys {
		add(command.Command{
			ID: key, Label: wordFormatCommands[key], Enabled: s.wordReady,
			Checked: func() bool { return s.wordChecked(key) },
			Run:     func(arg string) { s.wordFormatCommand(key, arg) },
		})
	}
	for _, option := range wordStyleOptions {
		add(command.Command{
			ID: "d:block:" + option.value, Label: option.label, Enabled: s.wordReady,
			Run: func(string) { s.applyWordStyle(option.id) },
		})
	}
}

func (s *Shell) wordReady() bool {
	v := s.activeDocument()
	return v != nil && v.editor != nil
}

func (s *Shell) wordRibbonEnabled(it ribbon.Item) bool {
	if !s.wordReady() {
		return false
	}
	if _, ok := wordFormatCommands[it.Action]; ok {
		return true
	}
	switch it.Label {
	case "粘贴", "剪切", "复制", "选择", "文字工具", "排版":
		return true
	}
	return false
}

func (s *Shell) wordChecked(action string) bool {
	v := s.activeDocument()
	if v == nil || v.editor == nil {
		return false
	}
	e := v.editor
	f := e.CurrentFont()
	switch action {
	case "brush":
		return e.PainterActive()
	case "exec:bold":
		return f.Bold
	case "exec:italic":
		return f.Italic
	case "exec:underline":
		return f.Underline != "" && f.Underline != "none"
	case "exec:strikeThrough":
		return f.Strike
	case "exec:superscript":
		return f.VertAlign == "superscript"
	case "exec:subscript":
		return f.VertAlign == "subscript"
	case "exec:insertUnorderedList", "exec:insertOrderedList":
		p := e.CurrentParagraph()
		level := e.Document.Numbering.Level(p.NumID, p.NumLevel)
		return p.NumID != 0 && (level.Format == "bullet") == strings.HasSuffix(action, "UnorderedList")
	case "exec:justifyLeft", "exec:justifyCenter", "exec:justifyRight", "exec:justifyFull":
		align := string(e.CurrentParagraph().Align)
		return align == wordJustify(action) || align == "" && action == "exec:justifyLeft"
	}
	return false
}

func wordJustify(action string) string {
	switch action {
	case "exec:justifyCenter":
		return "center"
	case "exec:justifyRight":
		return "right"
	case "exec:justifyFull":
		return "both"
	default:
		return "left"
	}
}

func wordHalfPoints(value string) int {
	for _, size := range wordSizes {
		if size.name == value {
			return size.halfPoints
		}
	}
	n, _ := strconv.ParseFloat(value, 64)
	return int(math.Round(n * 2))
}

func wordSizeDisplay(half int) string {
	if half <= 0 {
		return "五号"
	}
	for _, size := range wordSizes {
		if size.halfPoints == half {
			return size.name
		}
	}
	return strconv.FormatFloat(float64(half)/2, 'f', -1, 64)
}

func wordFontDisplay(font docx.RunProps) string {
	name := font.FontEastAsia
	if name == "" {
		name = font.FontASCII
	}
	if name == "" {
		return "宋体"
	}
	display := name
	for _, option := range wordFonts {
		if name == option.east || name == option.label {
			display = option.label
			break
		}
	}
	available := text.Families()
	for _, family := range available {
		if strings.EqualFold(family, name) {
			return display
		}
	}
	return name + "（已替换）"
}

func (s *Shell) applyWordStyle(id string) {
	if v := s.activeDocument(); v != nil && v.editor != nil {
		v.editor.ApplyStyle(id)
		s.wordChanged(v)
	}
}

func (s *Shell) wordFormatCommand(key, arg string) {
	v := s.activeDocument()
	if v == nil || v.editor == nil {
		return
	}
	e := v.editor
	active := e.CurrentFont()
	switch key {
	case "brush":
		e.StartPainter(arg == "sticky")
	case "d:border":
		s.openWordBorder(v)
	case "d:fontdlg":
		v.format.font = active
		v.format.fontSize = wordSizeDisplay(active.SizeHalfPt)
		v.format.fontShape = fontShape(active)
		v.format.fontUnder = active.Underline
		if v.format.fontUnder == "" {
			v.format.fontUnder = "none"
		}
		v.format.fontSpacing = wordPoints(active.SpacingTwips)
		v.format.fontOpen = true
	case "d:para":
		v.format.beginParagraph(e.CurrentParagraph())
	case "d:count":
		v.format.countOpen = true
	case "exec:insertUnorderedList", "exec:insertOrderedList":
		if s.wordChecked(key) {
			e.SetList("", "")
		} else if key == "exec:insertUnorderedList" {
			e.SetList("bullet", "•")
		} else {
			e.SetList("decimal", "%1.")
		}
	case "exec:justifyLeft", "exec:justifyCenter", "exec:justifyRight", "exec:justifyFull":
		e.FormatParagraphs(func(p *docx.ParaProps) { p.Align = docx.Align(wordJustify(key)) })
	case "exec:indent", "exec:outdent":
		delta := 360
		if key == "exec:outdent" {
			delta = -delta
		}
		e.FormatParagraphs(func(p *docx.ParaProps) { p.IndentLeftTwips = max(0, p.IndentLeftTwips+delta) })
	default:
		e.FormatText(func(p *docx.RunProps) {
			switch key {
			case "d:font":
				for _, option := range wordFonts {
					if option.label == arg {
						p.FontEastAsia, p.FontASCII = option.east, option.latin
						return
					}
				}
				if arg != "" {
					p.FontEastAsia, p.FontASCII = arg, arg
				}
			case "d:size":
				if size := wordHalfPoints(arg); size > 0 {
					p.SizeHalfPt = size
				}
			case "d:fcolor":
				p.Color = arg
			case "d:hilite":
				p.Highlight = arg
			case "exec:increaseFontSize", "exec:decreaseFontSize":
				size := active.SizeHalfPt
				if size <= 0 {
					size = 21
				}
				if key == "exec:increaseFontSize" {
					size += 2
				} else {
					size -= 2
				}
				p.SizeHalfPt = max(2, min(512, size))
			case "exec:removeFormat":
				*p = docx.RunProps{}
			case "exec:bold":
				p.Bold = !active.Bold
				p.BoldOff = active.Bold
			case "exec:italic":
				p.Italic = !active.Italic
				p.ItalicOff = active.Italic
			case "exec:strikeThrough":
				p.Strike = !active.Strike
				p.StrikeOff = active.Strike
			case "exec:underline":
				switch {
				case arg != "":
					p.Underline = arg
				case active.Underline == "" || active.Underline == "none":
					p.Underline = "single"
				default:
					p.Underline = "none"
				}
			case "exec:superscript", "exec:subscript":
				value := strings.TrimPrefix(key, "exec:")
				p.VertAlign = "baseline"
				if active.VertAlign != value {
					p.VertAlign = value
				}
			}
		})
	}
	s.wordChanged(v)
}

func (s *Shell) wordChanged(v *wordDocument) {
	if v == s.activeDocument() && v.editor != nil {
		s.ws.Active().Dirty = v.editor.Dirty()
		v.blinkStart = time.Now()
	}
}

func (s *Shell) handleWordButton(c *ui.Context, it ribbon.Item, hit ui.Interaction, bounds geom.Rect) bool {
	v := s.activeDocument()
	if v == nil || v.editor == nil || !s.wordRibbonEnabled(it) {
		return false
	}
	if (it.Dropdown || it.Kind == ribbon.Select) && s.openWordDropdown(c, bounds, it.Label) {
		return true
	}
	e := v.editor
	switch it.Label {
	case "粘贴":
		e.Paste(c.Window().ReadClipboard())
	case "剪切", "复制":
		if txt := e.SelectedText(); txt != "" {
			c.Window().WriteClipboard(txt)
			if it.Label == "剪切" {
				e.Delete(false)
			}
		}
	case "选择":
		e.SelectAll()
	case "文字工具":
		s.wordFormatCommand("d:fontdlg", "")
	case "排版":
		s.wordFormatCommand("d:para", "")
	case "格式刷":
		e.StartPainter(hit.Clicks >= 2)
	default:
		s.run(c, it.Action)
	}
	s.wordChanged(v)
	c.Invalidate()
	return true
}

func (s *Shell) openWordDropdown(c *ui.Context, r geom.Rect, title string) bool {
	v := s.activeDocument()
	if v == nil || v.editor == nil {
		return false
	}
	e := v.editor
	var items []widget.MenuItem
	add := func(label, key, arg string) {
		items = append(items, widget.MenuItem{
			Label: label, Run: func() { s.wordFormatCommand(key, arg); c.Invalidate() },
		})
	}
	switch title {
	case "字体":
		for _, font := range wordFonts {
			add(font.label, "d:font", font.label)
		}
	case "字号":
		for _, size := range wordSizes {
			add(size.name+"　"+wordSizeDisplayNumber(size.halfPoints), "d:size", size.name)
		}
	case "更多样式":
		for _, style := range wordStyleOptions {
			items = append(items, widget.MenuItem{Label: style.label, Run: func() { s.applyWordStyle(style.id); c.Invalidate() }})
		}
	case "下划线":
		for i, label := range wordUnderlineLabels {
			add(label, "exec:underline", wordUnderline[i])
		}
	case "字体颜色", "突出显示":
		key := "d:fcolor"
		if title == "突出显示" {
			key = "d:hilite"
		}
		add("无颜色", key, "none")
		for _, color := range []struct{ name, hex, highlight string }{
			{"黑色", "000000", "black"}, {"红色", "ff0000", "red"}, {"黄色", "ffff00", "yellow"}, {"绿色", "00ff00", "green"},
			{"青色", "00ffff", "cyan"}, {"蓝色", "0000ff", "blue"}, {"紫色", "ff00ff", "magenta"}, {"灰色", "c0c0c0", "lightGray"},
		} {
			value := color.hex
			if key == "d:hilite" {
				value = color.highlight
			}
			swatch := wordColor(color.hex, s.palette().Ink)
			items = append(items, widget.MenuItem{Label: color.name, Swatch: &swatch, Run: func() {
				s.wordFormatCommand(key, value)
				c.Invalidate()
			}})
		}
	case "项目符号", "编号":
		var styles []struct{ label, format, pattern string }
		if title == "项目符号" {
			styles = []struct{ label, format, pattern string }{{"●　实心圆", "bullet", "•"}, {"○　空心圆", "bullet", "○"}, {"■　方块", "bullet", "▪"}}
		} else {
			styles = []struct{ label, format, pattern string }{{"1. 2. 3.", "decimal", "%1."}, {"a) b) c)", "lowerLetter", "%1)"}, {"一、二、三、", "chineseCounting", "%1、"}, {"I. II. III.", "upperRoman", "%1."}}
		}
		for _, sty := range styles {
			items = append(items, widget.MenuItem{Label: sty.label, Run: func() { e.SetList(sty.format, sty.pattern); s.wordChanged(v); c.Invalidate() }})
		}
		items = append(items, widget.MenuItem{Label: "无", Run: func() { e.SetList("", ""); s.wordChanged(v); c.Invalidate() }})
	case "行距":
		for _, factor := range []float64{1, 1.15, 1.5, 2, 2.5, 3} {
			items = append(items, widget.MenuItem{Label: fmt.Sprintf("%g 倍", factor), Run: func() {
				e.FormatParagraphs(func(p *docx.ParaProps) { p.LineRule = "auto"; p.Line = int(math.Round(factor * 240)) })
				s.wordChanged(v)
				c.Invalidate()
			}})
		}
		add("段落选项…", "d:para", "")
	case "粘贴":
		for _, label := range []string{"粘贴", "只保留文本"} {
			items = append(items, widget.MenuItem{Label: label, Run: func() { e.Paste(c.Window().ReadClipboard()); s.wordChanged(v); c.Invalidate() }})
		}
	default:
		return false
	}
	widget.OpenMenu(c, title, items, geom.Pt(r.X, r.Y+r.H+3))
	return true
}

func wordSizeDisplayNumber(half int) string {
	return strconv.FormatFloat(float64(half)/2, 'f', -1, 64)
}

func fontShape(p docx.RunProps) string {
	if p.Bold && p.Italic {
		return "加粗 倾斜"
	}
	if p.Bold {
		return "加粗"
	}
	if p.Italic {
		return "倾斜"
	}
	return "常规"
}

func wordOptions(values, labels []string) []ui.Option {
	result := make([]ui.Option, len(values))
	for i, value := range values {
		name := value
		if len(labels) > i {
			name = labels[i]
		}
		result[i] = ui.Option{Label: name, Value: value}
	}
	return result
}

func wordField(c *ui.Context, labelText string, field func()) {
	ui.Row(c, func() {
		label(c, labelText, 12, c.Theme.TextSecondary).Layout(uilayout.W(92), uilayout.Shrink(0))
		ui.Column(c, field, uilayout.Grow(1), uilayout.MinW(0))
	}, uilayout.Middle(), uilayout.Gap(8), uilayout.Grow(1), uilayout.MinW(0))
}

func wordTextField(c *ui.Context, title string, value *string) {
	wordField(c, title, func() { ui.Input(c, value).A11yLabel(title).Layout(uilayout.Stretch()) })
}

func wordSelectField(c *ui.Context, title string, value *string, options []ui.Option) {
	wordField(c, title, func() { ui.Select(c, value, options).A11yLabel(title).Layout(uilayout.Stretch()) })
}

func (p *wordFormatDialog) beginParagraph(props docx.ParaProps) {
	p.para = props
	p.align = string(props.Align)
	if p.align == "" {
		p.align = "left"
	}
	p.rule = string(props.LineRule)
	if p.rule == "" {
		p.rule = "auto"
	}
	p.left, p.right, p.first = wordPoints(props.IndentLeftTwips), wordPoints(props.IndentRightTwips), wordPoints(props.IndentFirstTwips)
	p.before, p.after = wordPoints(props.SpacingBeforeTwips), wordPoints(props.SpacingAfterTwips)
	p.line = wordPoints(props.Line)
	if p.rule == "auto" {
		p.line = fmt.Sprintf("%g", float64(max(props.Line, 240))/240)
	}
	p.widow = props.WidowControl == nil || *props.WidowControl
	p.outline = "9"
	if props.OutlineSet {
		p.outline = strconv.Itoa(props.OutlineLevel)
	}
	p.tabs = ""
	for i, tab := range props.TabStopsTwips {
		if i > 0 {
			p.tabs += ", "
		}
		p.tabs += wordPoints(tab)
	}
	p.paraOpen = true
}

func wordPoints(twips int) string { return fmt.Sprintf("%g", float64(twips)/20) }
func parseWordNumber(s string) float64 {
	f, _ := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return 0
	}
	return max(-1e4, min(1e4, f))
}

func (s *Shell) drawWordFormatDialogs(c *ui.Context, v *wordDocument) {
	p := &v.format
	e := v.editor
	widget.Dialog(c, &widget.DialogSpec{
		Title: "字体", Width: 520, Centered: true, Tabs: []string{"字体", "字符间距"},
		Body: func(c *ui.Context, tab int) {
			ui.Column(c, func() {
				if tab == 0 {
					var east, names []string
					for _, font := range wordFonts {
						east = append(east, font.east)
						names = append(names, font.label)
					}
					ui.Row(c, func() {
						wordSelectField(c, "中文字体", &p.font.FontEastAsia, wordOptions(east, names))
						wordSelectField(c, "西文字体", &p.font.FontASCII, wordOptions([]string{"", "Arial", "Times New Roman", "Calibri"}, []string{"（使用中文字体）"}))
					}, uilayout.Gap(12))
					ui.Row(c, func() {
						wordSelectField(c, "字形", &p.fontShape, wordOptions([]string{"常规", "倾斜", "加粗", "加粗 倾斜"}, nil))
						wordTextField(c, "字号", &p.fontSize)
					}, uilayout.Gap(12))
					ui.Row(c, func() {
						wordTextField(c, "字体颜色", &p.font.Color)
						wordSelectField(c, "下划线", &p.fontUnder, wordOptions(wordUnderline, wordUnderlineLabels))
					}, uilayout.Gap(12))
					label(c, "效果", 12, s.palette().Ink2)
					ui.Row(c, func() {
						ui.Checkbox(c, "删除线", &p.font.Strike)
						ui.Checkbox(c, "小型大写字母", &p.font.SmallCaps)
						wordSelectField(c, "位置", &p.font.VertAlign, wordOptions([]string{"baseline", "superscript", "subscript"}, []string{"标准", "上标", "下标"}))
					}, uilayout.Gap(12))
					ui.Row(c, func() {
						emphasis := p.font.Emphasis != "" && p.font.Emphasis != "none"
						if ui.Checkbox(c, "着重号", &emphasis).Changed() {
							p.font.Emphasis = "none"
							if emphasis {
								p.font.Emphasis = "dot"
							}
						}
						ui.Checkbox(c, "隐藏文字", &p.font.Hidden)
					}, uilayout.Gap(12))
				} else {
					wordTextField(c, "间距（磅）", &p.fontSpacing)
				}
				label(c, "预览", 12, s.palette().Ink2)
				sample := e.SelectedText()
				if sample == "" {
					sample = "中文字体 AaBbCc"
				}
				preview, _ := docTextStyle(docFontSpec(p.font), float64(max(14, wordHalfPoints(p.fontSize)))/2, fontfallback.Chinese)
				ui.Row(c, func() {
					label(c, sample, max(12, preview.Size), wordColor(p.font.Color, s.palette().Ink)).FontFamily(preview.FontFamily).
						Weight(preview.Weight).Ellipsis()
				}, uilayout.H(58), uilayout.Center(), uilayout.Middle()).Bg(s.palette().Panel2).Border(1, s.palette().Line)
			}, uilayout.Pad(16), uilayout.Gap(9))
		},
		OnOK: func() bool {
			p.font.SizeHalfPt = max(2, wordHalfPoints(p.fontSize))
			p.font.Bold, p.font.Italic = strings.Contains(p.fontShape, "加粗"), strings.Contains(p.fontShape, "倾斜")
			p.font.BoldOff, p.font.ItalicOff, p.font.StrikeOff = !p.font.Bold, !p.font.Italic, !p.font.Strike
			p.font.Underline = p.fontUnder
			p.font.SmallCapsOff, p.font.HiddenOff = !p.font.SmallCaps, !p.font.Hidden
			p.font.SpacingTwips = int(math.Round(parseWordNumber(p.fontSpacing) * 20))
			e.FormatText(func(props *docx.RunProps) { *props = p.font })
			s.wordChanged(v)
			return true
		},
	}, &p.fontOpen)
	widget.Dialog(c, &widget.DialogSpec{
		Title: "段落", Width: 520, Centered: true, Tabs: []string{"缩进和间距", "换行和分页"},
		Body: func(c *ui.Context, tab int) {
			ui.Column(c, func() {
				if tab == 0 {
					label(c, "常规", 12, s.palette().Ink2)
					ui.Row(c, func() {
						wordSelectField(c, "对齐方式", &p.align, wordOptions(wordAlign, wordAlignLabels))
						wordSelectField(c, "大纲级别", &p.outline, wordOptions([]string{"9", "0", "1", "2"}, []string{"正文文本", "1 级", "2 级", "3 级"}))
					}, uilayout.Gap(12))
					label(c, "缩进（磅）", 12, s.palette().Ink2)
					ui.Row(c, func() { wordTextField(c, "文本之前", &p.left); wordTextField(c, "首行缩进", &p.first) }, uilayout.Gap(12))
					ui.Row(c, func() { wordTextField(c, "文本之后", &p.right); wordTextField(c, "制表位", &p.tabs) }, uilayout.Gap(12))
					label(c, "间距", 12, s.palette().Ink2)
					ui.Row(c, func() {
						wordTextField(c, "段前（磅）", &p.before)
						wordSelectField(c, "行距", &p.rule, wordOptions([]string{"auto", "atLeast", "exact"}, []string{"多倍行距", "最小值", "固定值"}))
					}, uilayout.Gap(12))
					ui.Row(c, func() { wordTextField(c, "段后（磅）", &p.after); wordTextField(c, "设置值", &p.line) }, uilayout.Gap(12))
					label(c, "预览", 12, s.palette().Ink2)
					ui.Column(c, func() {
						for _, width := range []float32{246, 231, 246, 150} {
							ui.Div(c, uilayout.Size(width, 3)).Bg(s.palette().Ink3)
						}
					}, uilayout.H(76), uilayout.Pad(10), uilayout.Gap(7)).Bg(s.palette().Panel2)
				} else {
					label(c, "分页", 12, s.palette().Ink2)
					ui.Checkbox(c, "孤行控制", &p.widow)
					ui.Checkbox(c, "与下段同页", &p.para.KeepNext)
					ui.Checkbox(c, "段前分页", &p.para.PageBreakBefore)
				}
			}, uilayout.Pad(16), uilayout.Gap(9))
		},
		OnOK: func() bool {
			p.para.Align = docx.Align(p.align)
			p.para.LineRule = docx.LineRule(p.rule)
			p.para.Line = int(math.Round(parseWordNumber(p.line) * 20))
			if p.rule == "auto" {
				p.para.Line = int(math.Round(parseWordNumber(p.line) * 240))
			}
			p.para.OutlineLevel, _ = strconv.Atoi(p.outline)
			p.para.OutlineSet = true
			p.para.IndentLeftTwips = int(math.Round(parseWordNumber(p.left) * 20))
			p.para.IndentRightTwips = int(math.Round(parseWordNumber(p.right) * 20))
			p.para.IndentFirstTwips = int(math.Round(parseWordNumber(p.first) * 20))
			p.para.SpacingBeforeTwips = int(math.Round(parseWordNumber(p.before) * 20))
			p.para.SpacingAfterTwips = int(math.Round(parseWordNumber(p.after) * 20))
			widow := p.widow
			p.para.WidowControl = &widow
			p.para.TabStopsTwips = nil
			for _, value := range strings.FieldsFunc(p.tabs, func(r rune) bool { return r == ',' || r == '，' }) {
				if n := parseWordNumber(value); n > 0 {
					p.para.TabStopsTwips = append(p.para.TabStopsTwips, int(math.Round(n*20)))
				}
			}
			e.FormatParagraphs(func(props *docx.ParaProps) { *props = p.para })
			s.wordChanged(v)
			return true
		},
	}, &p.paraOpen)
	widget.Dialog(c, &widget.DialogSpec{
		Title: "字数统计", Width: 360, OK: "关闭", NoCancel: true,
		Body: func(c *ui.Context, _ int) {
			n := e.WordCount()
			ui.Column(c, func() {
				for _, item := range []struct {
					name  string
					value int
				}{{"页数", len(e.Layout.Pages)}, {"字数", n.Words},
					{"字符数（不计空格）", n.NonSpace}, {"字符数（计空格）", n.Characters}, {"段落数", n.Paragraphs},
					{"中文字符", n.CJK}, {"西文单词", n.Western}} {
					ui.Row(c, func() {
						label(c, item.name, 13, s.palette().Ink2)
						ui.Div(c, uilayout.Grow(1))
						label(c, fmt.Sprint(item.value), 13, s.palette().Ink)
					}, uilayout.Middle())
				}
			}, uilayout.Gap(8), uilayout.Pad(16))
		},
	}, &p.countOpen)
}

func docFontSpec(font docx.RunProps) layout.FontSpec {
	return layout.FontSpec{Family: font.FontASCII, EastAsia: font.FontEastAsia, Bold: font.Bold, Italic: font.Italic}
}
