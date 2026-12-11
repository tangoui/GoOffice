package shell

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/tangoui/tango/ui"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/ui/docview"
)

func wordSemanticEditCases() []ribbonSemanticCase {
	var cases []ribbonSemanticCase
	for _, tc := range []ribbonSemanticCase{
		semanticCase("home", "字体…"), semanticCase("home", "文字工具"), semanticCase("home", "设置", "字体"),
	} {
		tc.fill = func(t *testing.T, d *ui.Driver) {
			semanticType(t, d, i18n.T("ribbon.toolbar.fontSize"), "29")
			semanticType(t, d, i18n.T("ribbon.toolbar.fontColor"), "AB0255")
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			p := wordSemanticFirstRun(t, m)
			semanticEqual(t, "size", p.SizeHalfPt, 58)
			semanticEqual(t, "color", strings.ToUpper(p.Color), "AB0255")
		}
		cases = append(cases, tc)
	}
	for _, tc := range []ribbonSemanticCase{
		semanticCase("home", "行距"), semanticCase("home", "行距选项", "段落选项…"),
		semanticCase("home", "段落…"), semanticCase("home", "段落布局", "制表位"),
		semanticCase("home", "排版"), semanticCase("home", "设置", "段落…"),
		semanticCase("page", "设置", "段落…"),
	} {
		tc.fill = func(t *testing.T, d *ui.Driver) {
			semanticType(t, d, i18n.T("word.commands.beforeText"), "11.5")
			semanticType(t, d, i18n.T("word.commands.afterText"), "5")
			semanticType(t, d, i18n.T("word.commands.tabs"), "24,48")
			semanticType(t, d, i18n.T("word.commands.afterPt"), "7")
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			p := wordSemanticParagraph(t, m).Props
			semanticEqual(t, "left indent", p.IndentLeftTwips, 230)
			semanticEqual(t, "right indent", p.IndentRightTwips, 100)
			semanticEqual(t, "after paragraph", p.SpacingAfterTwips, 140)
			semanticEqual(t, "tab stops", slices.Equal(p.TabStopsTwips, []int{480, 960}), true)
		}
		cases = append(cases, tc)
	}
	for _, tc := range []ribbonSemanticCase{
		semanticCase("insert", "页眉页脚", "页眉页脚"),
		semanticCase("page", "页眉页脚"),
		semanticCase("insert", "页码", "插入页码", "页眉"),
		semanticCase("insert", "页码", "插入页码", "页脚"),
		semanticCase("page", "页码", "插入页码", "页眉"),
		semanticCase("page", "页码", "插入页码", "页脚"),
	} {
		footer := len(tc.path) > 0 && tc.path[len(tc.path)-1] == "页脚"
		number := tc.button == "页码"
		tc.fill = func(t *testing.T, d *ui.Driver) {
			semanticType(t, d, i18n.T("word.insert.content"), "Header check")
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			section := m.word.Sections[0]
			blocks := m.word.Headers[section.HeaderRefs["default"]]
			if footer {
				blocks = m.word.Footers[section.FooterRefs["default"]]
			}
			if len(blocks) == 0 {
				t.Fatal("header or footer not saved")
			}
			p := blocks[0].(*docx.Paragraph)
			semanticEqual(t, "header/footer content", strings.Contains(p.Text(), "Header check"), true)
			semanticEqual(t, "PAGE field", slices.ContainsFunc(p.Inlines, func(i docx.Inline) bool {
				field, ok := i.(*docx.Field)
				return ok && strings.TrimSpace(field.Instruction) == "PAGE"
			}), number)
		}
		cases = append(cases, tc)
	}
	customColumns := semanticCase("page", "分栏", "更多分栏…")
	customColumns.fill = func(t *testing.T, d *ui.Driver) {
		semanticType(t, d, i18n.T("word.insert.numberOfColumns"), "4")
		semanticType(t, d, i18n.T("doc.dropdown.gapCM"), "1.27")
	}
	customColumns.check = func(t *testing.T, m ribbonSemanticModel) {
		section := m.word.Sections[0]
		semanticEqual(t, "columns", section.Cols, 4)
		semanticEqual(t, "gap", section.ColumnGapTwips, 720)
	}
	cases = append(cases, customColumns)

	for _, entry := range []struct{ label, color, highlight string }{
		{"无颜色", "auto", "none"}, {"黑色", "000000", "black"}, {"红色", "FF0000", "red"}, {"黄色", "FFFF00", "yellow"},
		{"绿色", "00FF00", "green"}, {"青色", "00FFFF", "cyan"}, {"蓝色", "0000FF", "blue"}, {"紫色", "FF00FF", "magenta"}, {"灰色", "C0C0C0", "lightGray"},
	} {
		for _, button := range []string{"字体颜色选项", "突出显示选项"} {
			tc := semanticCase("home", button, entry.label)
			tc.setup = func(_ *testing.T, s *Shell) {
				s.activeDocument().editor.FormatText(func(p *docx.RunProps) { p.Color, p.Highlight = "123456", "yellow" })
			}
			tc.check = func(t *testing.T, m ribbonSemanticModel) {
				p := wordSemanticFirstRun(t, m)
				if button == "突出显示选项" {
					semanticEqual(t, "highlight", p.Highlight, entry.highlight)
					semanticEqual(t, "unrelated color", p.Color, "123456")
				} else {
					semanticEqual(t, "font color", strings.ToUpper(p.Color), strings.ToUpper(entry.color))
					semanticEqual(t, "unrelated highlight", p.Highlight, "yellow")
				}
			}
			cases = append(cases, tc)
		}
	}
	for _, entry := range []struct{ label, shade string }{
		{"无底纹", "auto"}, {"浅蓝", "DBEAFE"}, {"浅绿", "DCFCE7"}, {"浅黄", "FEF3C7"}, {"浅灰", "F3F4F6"}, {"浅粉", "FCE7F3"},
	} {
		for _, button := range []string{"底纹", "底纹选项"} {
			tc := semanticCase("home", button, entry.label)
			tc.check = func(t *testing.T, m ribbonSemanticModel) {
				semanticEqual(t, "paragraph shading", wordSemanticParagraph(t, m).Props.Shading, entry.shade)
			}
			cases = append(cases, tc)
		}
	}
	for _, entry := range []struct{ label, side string }{
		{"上框线", "top"}, {"右框线", "right"}, {"下框线", "bottom"}, {"左框线", "left"}, {"所有边框", "all"}, {"无边框", "none"},
	} {
		for _, button := range []string{"边框", "边框选项"} {
			tc := semanticCase("home", button, entry.label)
			tc.check = func(t *testing.T, m ribbonSemanticModel) {
				p := wordSemanticParagraph(t, m).Props
				for _, side := range []string{"top", "right", "bottom", "left"} {
					style := p.Borders[side].Style
					switch {
					case entry.side == "none":
						semanticEqual(t, "border "+side, style, "nil")
					case entry.side == "all" || entry.side == side:
						semanticEqual(t, "border "+side, style, "single")
					default:
						semanticEqual(t, "border "+side, style, "")
					}
				}
			}
			cases = append(cases, tc)
		}
	}
	for _, entry := range []struct{ button, leaf, format, pattern string }{
		{"项目符号", "", "bullet", "•"}, {"编号", "", "decimal", "%1."},
		{"项目符号选项", "●　实心圆", "bullet", "•"}, {"项目符号选项", "○　空心圆", "bullet", "○"}, {"项目符号选项", "■　方块", "bullet", "▪"}, {"项目符号选项", "无", "", ""},
		{"编号选项", "1. 2. 3.", "decimal", "%1."}, {"编号选项", "a) b) c)", "lowerLetter", "%1)"}, {"编号选项", "一、二、三、", "chineseCounting", "%1、"}, {"编号选项", "I. II. III.", "upperRoman", "%1."}, {"编号选项", "无", "", ""},
	} {
		tc := semanticCase("home", entry.button)
		if entry.leaf != "" {
			tc.path = []string{entry.leaf}
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			p := wordSemanticParagraph(t, m).Props
			if entry.format == "" {
				semanticEqual(t, "list removed", p.NumID, 0)
				return
			}
			level := m.word.Numbering.Level(p.NumID, p.NumLevel)
			semanticEqual(t, "number format", level.Format, entry.format)
			semanticEqual(t, "number pattern", level.Text, entry.pattern)
		}
		cases = append(cases, tc)
	}
	for _, entry := range []struct {
		button, leaf         string
		rows, cols, row, col int
	}{
		{"在上方插入行", "", 4, 3, 1, 0}, {"在下方插入行", "", 4, 3, 0, 0},
		{"在左侧插入列", "", 3, 4, 0, 1}, {"在右侧插入列", "", 3, 4, 0, 0},
		{"删除", "删除行", 2, 3, -1, -1}, {"删除", "删除列", 3, 2, -1, -1}, {"删除", "删除表格", 0, 0, -1, -1},
	} {
		tc := semanticCase("tableTools", entry.button)
		if entry.leaf != "" {
			tc.path = []string{entry.leaf}
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			var table *docx.Table
			for _, block := range m.word.Body {
				if v, ok := block.(*docx.Table); ok {
					table = v
					break
				}
			}
			if entry.rows == 0 {
				semanticEqual(t, "table removed", table == nil, true)
				return
			}
			if table == nil {
				t.Fatal("table missing")
			}
			semanticEqual(t, "table rows", len(table.Rows), entry.rows)
			semanticEqual(t, "table columns", len(table.Grid), entry.cols)
			if entry.row >= 0 && entry.row < len(table.Rows) && entry.col < len(table.Rows[entry.row].Cells) {
				blocks := table.Rows[entry.row].Cells[entry.col].Blocks
				semanticEqual(t, "original cell position", blocks[0].(*docx.Paragraph).Text(), "Table cell")
			}
		}
		cases = append(cases, tc)
	}
	for i := 1; i <= 9; i++ {
		tc := semanticCase("references", "目录级别", fmt.Sprintf("%d 级", i))
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			p := wordSemanticParagraph(t, m).Props
			semanticEqual(t, "outline level", p.OutlineLevel, i-1)
			semanticEqual(t, "outline present", p.OutlineSet, true)
		}
		cases = append(cases, tc)
	}
	for _, glyph := range []string{"©", "®", "™", "§", "°", "±", "×", "÷", "≤", "≥", "→", "★", "✓", "…"} {
		tc := semanticCase("insert", "符号", glyph)
		tc.setup = func(_ *testing.T, s *Shell) {
			s.activeDocument().editor.SetCaret(docview.Pos{Path: []int{0}, Offset: 0}, false)
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			semanticEqual(t, "symbol insertion", strings.HasPrefix(wordSemanticParagraph(t, m).Text(), glyph+"Alpha"), true)
		}
		cases = append(cases, tc)
	}
	return cases
}
