package shell

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/tangoui/tango/ui"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/docx"
)

func wordSemanticStructureCases() []ribbonSemanticCase {
	var cases []ribbonSemanticCase
	for _, tab := range []string{"home", "tableTools"} {
		for _, style := range []struct{ label, id string }{
			{"正文", "Normal"}, {"标题 1", "Heading1"}, {"标题 2", "Heading2"}, {"标题 3", "Heading3"},
			{"标题 4", "Heading4"}, {"标题 5", "Heading5"}, {"标题 6", "Heading6"}, {"引用", "Quote"}, {"清除样式", ""},
		} {
			buttons := []string{"更多样式"}
			if tab == "home" && (style.id == "Normal" || style.id == "Heading1" || style.id == "Heading2" || style.id == "Quote") {
				buttons = append(buttons, style.label)
			}
			for _, button := range buttons {
				tc := semanticCase(tab, button)
				if button == "更多样式" {
					tc.path = []string{style.label}
				}
				tc.check = func(t *testing.T, m ribbonSemanticModel) {
					var p *docx.Paragraph
					if tab == "home" {
						p = wordSemanticParagraph(t, m)
					} else {
						p = wordSemanticTable(t, m).Rows[0].Cells[0].Blocks[0].(*docx.Paragraph)
					}
					semanticEqual(t, "paragraph style ID", p.Props.StyleID, style.id)
				}
				cases = append(cases, tc)
			}
		}
		for _, label := range []string{"新建样式", "修改当前样式"} {
			tc := semanticCase(tab, "更多样式", label)
			tc.fill = func(t *testing.T, d *ui.Driver) {
				semanticType(t, d, i18n.T("doc.parity.styleName"), "Audit paragraph style")
				semanticType(t, d, i18n.T("ribbon.toolbar.fontSize"), "27")
			}
			tc.check = func(t *testing.T, m ribbonSemanticModel) {
				if m.word.Styles == nil {
					t.Fatal("styles missing")
				}
				for _, style := range m.word.Styles.ByID {
					if style.Name == "Audit paragraph style" {
						semanticEqual(t, "saved font size", style.Run.SizeHalfPt, 54)
						return
					}
				}
				t.Fatal("named style missing")
			}
			cases = append(cases, tc)
		}
	}
	for _, item := range []struct{ label, id, shade string }{
		{"网格", "TableGrid", ""}, {"浅色", "LightShading", "F1F5F9"}, {"蓝色", "LightShading-Accent1", "DBEAFE"}, {"绿色", "LightShading-Accent6", "DCFCE7"},
	} {
		tc := semanticCase("tableTools", item.label)
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			table := wordSemanticTable(t, m)
			semanticEqual(t, "table style ID", table.Props.StyleID, item.id)
			semanticEqual(t, "header cell shade", strings.ToUpper(table.Rows[0].Cells[0].Shading), item.shade)
			semanticEqual(t, "inside horizontal border", table.Props.Borders["insideH"].Style, "single")
		}
		cases = append(cases, tc)
	}
	for _, item := range []struct {
		label string
		check func(*testing.T, *docx.Table)
	}{
		{"标题行", func(t *testing.T, table *docx.Table) {
			semanticEqual(t, "header row toggled", table.Rows[0].Header, false)
		}},
		{"镶边行", func(t *testing.T, table *docx.Table) {
			semanticEqual(t, "second row shade", strings.ToUpper(table.Rows[1].Cells[0].Shading), "F1F5FF")
		}},
		{"合并单元格", func(t *testing.T, table *docx.Table) {
			semanticEqual(t, "merge spans two columns", table.Rows[0].Cells[0].GridSpan, 2)
		}},
		{"根据内容调整", func(t *testing.T, table *docx.Table) {
			semanticEqual(t, "first column width", table.Grid[0], 1700)
			semanticEqual(t, "second column width", table.Grid[1], 600)
		}},
	} {
		tc := semanticCase("tableTools", item.label)
		tc.check = func(t *testing.T, m ribbonSemanticModel) { item.check(t, wordSemanticTable(t, m)) }
		cases = append(cases, tc)
	}
	for _, item := range []struct{ label, shade, align, border string }{
		{"浅蓝", "DBEAFE", "", ""}, {"浅绿", "DCFCE7", "", ""}, {"浅黄", "FEF3C7", "", ""}, {"浅灰", "F3F4F6", "", ""},
		{"左对齐", "", "left", ""}, {"居中对齐", "", "center", ""}, {"右对齐", "", "right", ""}, {"两端对齐", "", "both", ""},
		{"所有边框", "", "", "single"}, {"无边框", "", "", "none"},
	} {
		tc := semanticCase("tableTools", "底纹", item.label)
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			cell := wordSemanticTable(t, m).Rows[0].Cells[0]
			if item.shade != "" {
				semanticEqual(t, "table cell shading", strings.ToUpper(cell.Shading), item.shade)
			}
			if item.align != "" {
				semanticEqual(t, "cell text alignment", cell.Blocks[0].(*docx.Paragraph).Props.Align, docx.Align(item.align))
			}
			if item.border != "" {
				table := wordSemanticTable(t, m)
				if item.border == "none" {
					for _, side := range []string{"left", "right", "top", "bottom", "insideH", "insideV"} {
						semanticEqual(t, "disabled "+side+" border", table.Props.Borders[side].Style, "nil")
					}
				} else {
					semanticEqual(t, "table bottom border", table.Props.Borders["bottom"].Style, item.border)
					semanticEqual(t, "table inner horizontal border", table.Props.Borders["insideH"].Style, item.border)
				}
			}
		}
		cases = append(cases, tc)
	}

	for _, item := range []struct {
		label string
		twips int
	}{{"增加缩进", 720}, {"减少缩进", 0}} {
		for _, button := range []string{item.label, "段落布局"} {
			tc := semanticCase("home", button)
			if button == "段落布局" {
				tc.path = []string{item.label}
			}
			tc.check = func(t *testing.T, m ribbonSemanticModel) {
				semanticEqual(t, "left indent", wordSemanticParagraph(t, m).Props.IndentLeftTwips, item.twips)
			}
			cases = append(cases, tc)
		}
	}
	for _, item := range []struct {
		label string
		size  int
	}{{"增大字号", 24}, {"减小字号", 20}} {
		tc := semanticCase("home", item.label)
		tc.setup = func(_ *testing.T, s *Shell) {
			s.activeDocument().editor.FormatText(func(p *docx.RunProps) { p.SizeHalfPt = 22 })
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			semanticEqual(t, "size adjustment", wordSemanticFirstRun(t, m).SizeHalfPt, item.size)
		}
		cases = append(cases, tc)
	}
	for _, tab := range []string{"page", "references"} {
		for _, entry := range []struct {
			label  string
			levels int
		}{
			{"插入目录", 3}, {"自动目录（2 级）", 2}, {"自动目录（3 级）", 3}, {"删除目录", 0},
		} {
			tc := semanticCase(tab, "目录", entry.label)
			tc.check = func(t *testing.T, m ribbonSemanticModel) {
				fields := wordSemanticFields(m.word, "TOC")
				if entry.levels == 0 {
					semanticEqual(t, "heading TOC removed", len(fields), 0)
				} else {
					semanticEqual(t, "TOC field", slices.Equal(fields, []string{fmt.Sprintf(`TOC \o "1-%d"`, entry.levels)}), true)
				}
			}
			cases = append(cases, tc)
		}
	}
	for _, item := range []struct {
		tab, button string
		path        []string
	}{
		{"insert", "页眉页脚", []string{"页码", "删除页码"}}, {"insert", "页码", []string{"删除页码"}}, {"page", "页码", []string{"删除页码"}},
	} {
		tc := semanticCase(item.tab, item.button, item.path...)
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			for _, mapOfParts := range []map[string][]docx.Block{
				m.word.Headers, m.word.Footers,
			} {
				for _, blocks := range mapOfParts {
					for _, item := range blocks {
						if p, ok := item.(*docx.Paragraph); ok {
							for _, in := range p.Inlines {
								if f, ok := in.(*docx.Field); ok && strings.TrimSpace(f.Instruction) == "PAGE" {
									t.Fatal("PAGE field survived")
								}
							}
						}
					}
				}
			}
		}
		cases = append(cases, tc)
	}
	return cases
}

func wordSemanticTable(t *testing.T, m ribbonSemanticModel) *docx.Table {
	t.Helper()
	for _, block := range m.word.Body {
		if table, ok := block.(*docx.Table); ok {
			return table
		}
	}
	t.Fatal("expected table")
	return nil
}

func wordSemanticFields(doc *docx.Document, prefix string) []string {
	var result []string
	for _, block := range doc.Body {
		if p, ok := block.(*docx.Paragraph); ok {
			for _, in := range p.Inlines {
				if field, ok := in.(*docx.Field); ok && strings.HasPrefix(field.Instruction, prefix) {
					result = append(result, field.Instruction)
				}
			}
		}
	}
	return result
}
