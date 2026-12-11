package shell

import (
	"slices"
	"strings"
	"testing"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/ui/docview"
)

func wordSemanticInsertCases() []ribbonSemanticCase {
	var cases []ribbonSemanticCase
	start := func(_ *testing.T, s *Shell) {
		s.activeDocument().editor.SetCaret(docview.Pos{Path: []int{0}}, false)
	}
	cover := semanticCase("insert", "封面页")
	cover.confirm = i18n.T("ribbon.toolbar.insert")
	cover.fill = func(t *testing.T, d *ui.Driver) {
		semanticType(t, d, i18n.T("shell.properties.title"), "Audit title")
		semanticType(t, d, i18n.T("doc.parity.coverSubtitle"), "Audit subtitle")
		semanticType(t, d, i18n.T("shell.properties.author"), "Audit author")
	}
	cover.check = func(t *testing.T, m ribbonSemanticModel) {
		for i, want := range []string{"Audit title", "Audit subtitle", "Audit author\n"} {
			semanticEqual(t, "cover content", m.word.Body[i].(*docx.Paragraph).Text(), want)
		}
		semanticEqual(t, "alignment", wordSemanticParagraph(t, m).Props.Align, "center")
	}
	cases = append(cases, cover)
	bookmark := semanticCase("insert", "书签")
	bookmark.confirm = i18n.T("doc.parity.bookmarkAdd")
	bookmark.cancel = i18n.T("shell.commands.close")
	bookmark.fill = func(t *testing.T, d *ui.Driver) {
		semanticType(t, d, i18n.T("doc.parity.bookmarkName"), "auditBookmark")
	}
	bookmark.check = func(t *testing.T, m ribbonSemanticModel) {
		p := wordSemanticParagraph(t, m)
		for _, item := range p.Inlines {
			_, name, opening, ok := m.word.BookmarkMarker(item)
			if ok && opening && name == "auditBookmark" {
				return
			}
		}
		t.Fatal("bookmark marker not inserted")
	}
	cases = append(cases, bookmark)
	for _, item := range []struct{ label, value string }{
		{"横排文本框", "Horizontal text audit"}, {"竖排文本框", "Vertical text audit"}, {"多行文字", "Line one\nLine two"},
	} {
		tc := semanticCase("insert", "文本框", item.label)
		tc.setup = start
		tc.fill = func(t *testing.T, d *ui.Driver) { semanticType(t, d, i18n.T("word.insert.content"), item.value) }
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			for _, inline := range wordSemanticParagraph(t, m).Inlines {
				if box, ok := inline.(*docx.TextBox); ok {
					var lines []string
					for _, block := range box.Blocks {
						if p, ok := block.(*docx.Paragraph); ok {
							lines = append(lines, p.Text())
						}
					}
					semanticEqual(t, "text box body", strings.Join(lines, "\n"), item.value)
					return
				}
			}
			t.Fatal("text box missing")
		}
		cases = append(cases, tc)
	}
	art := semanticCase("insert", "艺术字")
	art.setup = start
	art.fill = func(t *testing.T, d *ui.Driver) { semanticType(t, d, i18n.T("ribbon.toolbar.text"), "Art audit") }
	art.check = func(t *testing.T, m ribbonSemanticModel) {
		for _, inline := range wordSemanticParagraph(t, m).Inlines {
			if item, ok := inline.(*docx.WordArt); ok {
				semanticEqual(t, "word art text", item.Text, "Art audit")
				semanticEqual(t, "word art color", item.Color, "2B6CF0")
				return
			}
		}
		t.Fatal("word art missing")
	}
	cases = append(cases, art)
	for _, item := range []struct{ label, formula, fragment string }{
		{"插入新公式", "a^2 + b^2 = c^2", "c"}, {"插入 LaTeX", `\frac{11}{27}`, "27"},
		{"二次方程求根公式", "", "4"}, {"勾股定理", "", "c"}, {"圆的面积", "", "π"}, {"求和", "", "x"}, {"分数", "", "b"},
	} {
		tc := semanticCase("insert", "公式", item.label)
		tc.setup = start
		if item.formula != "" {
			tc.fill = func(t *testing.T, d *ui.Driver) {
				semanticType(t, d, i18n.T("word.equation.linearInput"), item.formula)
			}
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			for _, inline := range wordSemanticParagraph(t, m).Inlines {
				if eq, ok := inline.(*docx.Equation); ok {
					semanticEqual(t, "equation contains expected operand", strings.Contains(eq.Linear(), item.fragment), true)
					return
				}
			}
			t.Fatal("equation missing")
		}
		cases = append(cases, tc)
	}
	for _, item := range []struct{ label, geom string }{
		{"矩形", "rect"}, {"圆角矩形", "roundRect"}, {"椭圆", "ellipse"}, {"三角形", "triangle"}, {"菱形", "diamond"}, {"向右箭头", "rightArrow"},
	} {
		tc := semanticCase("insert", "形状", item.label)
		tc.setup = start
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			for _, inline := range wordSemanticParagraph(t, m).Inlines {
				if shape, ok := inline.(*docx.TextBox); ok {
					semanticEqual(t, "drawing geometry", shape.Geometry, item.geom)
					return
				}
			}
			t.Fatal("shape missing")
		}
		cases = append(cases, tc)
	}
	code := semanticCase("insert", "文档部件", "代码块")
	code.setup = start
	code.fill = func(t *testing.T, d *ui.Driver) {
		semanticType(t, d, i18n.T("doc.dropdown.codeBlock"), "let count = 42")
	}
	code.check = func(t *testing.T, m ribbonSemanticModel) {
		p := wordSemanticParagraph(t, m)
		for _, inline := range p.Inlines {
			if r, ok := inline.(*docx.Run); ok && r.Text == "let count = 42" {
				semanticEqual(t, "code font", r.Props.FontASCII, "Courier New")
				return
			}
		}
		t.Fatal("code block missing")
	}
	cases = append(cases, code)
	for _, item := range []struct{ label, code string }{{"页码", "PAGE"}, {"总页数", "NUMPAGES"}} {
		tc := semanticCase("insert", "文档部件", "域", item.label)
		tc.setup = start
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			p := wordSemanticParagraph(t, m)
			semanticEqual(t, "field present", slices.ContainsFunc(p.Inlines, func(i docx.Inline) bool {
				f, ok := i.(*docx.Field)
				return ok && strings.TrimSpace(f.Instruction) == item.code
			}), true)
		}
		cases = append(cases, tc)
	}
	notes := semanticCase("references", "设置", "脚注和尾注")
	notes.fill = func(t *testing.T, d *ui.Driver) {
		click(t, d, a11y.RoleCombobox, i18n.T("doc.dropdown.noteType"))
		click(t, d, a11y.RoleOption, i18n.T("doc.dropdown.endnote"))
		click(t, d, a11y.RoleCombobox, i18n.T("ribbon.toolbar.format"))
		click(t, d, a11y.RoleOption, "I, II, III")
		semanticType(t, d, i18n.T("doc.dropdown.startNumber"), "17")
	}
	notes.check = func(t *testing.T, m ribbonSemanticModel) {
		p := m.word.NoteNumbering(true)
		semanticEqual(t, "endnote numbering", p, docx.NoteNumbering{Start: 17, Format: "upperRoman"})
	}
	return append(cases, notes)
}
