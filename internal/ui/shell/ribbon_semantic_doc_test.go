package shell

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/ui/docview"
)

func TestRibbonSemantic_DOC(t *testing.T) {
	cases := append(wordSemanticDialogs(), wordSemanticDirect()...)
	cases = append(cases, wordSemanticEditCases()...)
	cases = append(cases, wordSemanticPageCases()...)
	cases = append(cases, wordSemanticViews()...)
	cases = append(cases, wordSemanticInsertCases()...)
	cases = append(cases, wordSemanticStructureCases()...)
	cases = append(cases, wordSemanticReviewCases()...)
	cases = append(cases, wordSemanticMiscCases()...)
	cases = append(cases, wordSemanticSupplementalDialogs()...)
	cases = append(cases, wordSemanticReportCases()...)
	cases = append(cases, wordSemanticWorkflowCases()...)
	runRibbonSemantic(t, kind.DOC, append(cases, semanticMacroCase("tools", "宏"), semanticMacroSecurityCase("宏安全性", "doc.parity.disableMacros")))
}

func wordSemanticParagraph(t *testing.T, m ribbonSemanticModel) *docx.Paragraph {
	t.Helper()
	p, ok := m.word.Body[0].(*docx.Paragraph)
	if !ok {
		t.Fatalf("first block is %T", m.word.Body[0])
	}
	return p
}

func wordSemanticFirstRun(t *testing.T, m ribbonSemanticModel) docx.RunProps {
	t.Helper()
	for _, inline := range wordSemanticParagraph(t, m).Inlines {
		if run, ok := inline.(*docx.Run); ok && run.Text != "" {
			semanticEqual(t, "formatted text", run.Text, "Alpha")
			return run.Props
		}
	}
	t.Fatal("first paragraph has no text")
	return docx.RunProps{}
}

func wordSemanticDialogs() []ribbonSemanticCase {
	var cases []ribbonSemanticCase
	for _, tc := range []ribbonSemanticCase{
		semanticCase("home", "查找替换", "替换…"),
		semanticCase("home", "替换"),
	} {
		tc.confirm, tc.cancel = "全部替换", "关闭"
		tc.fill = func(t *testing.T, d *ui.Driver) {
			semanticType(t, d, i18n.T("word.review.findWhat"), "alpha")
			semanticType(t, d, i18n.T("word.spelling.replaceWith"), "pear")
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			semanticEqual(t, "replacement count", strings.Count(m.word.BodyText(), "pear"), 2)
			semanticEqual(t, "old text", strings.Contains(strings.ToLower(m.word.BodyText()), "alpha"), false)
		}
		cases = append(cases, tc)
	}
	for _, tc := range []ribbonSemanticCase{
		semanticCase("page", "页边距", "自定义页边距…"),
		semanticCase("page", "纸张方向", "自定义设置…"),
		semanticCase("page", "设置", "页面设置…"),
	} {
		tc.fill = func(t *testing.T, d *ui.Driver) {
			for _, f := range []struct{ key, value string }{{"top", "1.27"}, {"right", "1.905"}, {"bottom", "2.54"}, {"left", "3.175"}} {
				semanticType(t, d, i18n.T("word.view."+f.key), f.value)
			}
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			semanticEqual(t, "margins in twips", m.word.Sections[0].Margins, [4]int{720, 1080, 1440, 1800})
		}
		cases = append(cases, tc)
	}
	for _, tc := range []ribbonSemanticCase{
		semanticCase("page", "水印", "插入水印…"),
		semanticCase("page", "背景", "水印", "插入水印…"),
	} {
		tc.fill = func(t *testing.T, d *ui.Driver) { semanticType(t, d, i18n.T("word.watermark.text"), "DOC audit 27") }
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			semanticEqual(t, "watermark", m.word.Watermark(0, -1).Text, "DOC audit 27")
		}
		cases = append(cases, tc)
	}
	for _, label := range []string{"插入脚注", "插入尾注"} {
		tc := semanticCase("references", label)
		tc.setup = func(t *testing.T, s *Shell) {
			s.activeDocument().editor.SetCaret(docview.Pos{Path: []int{0}, Offset: 5}, false)
		}
		tc.fill = func(t *testing.T, d *ui.Driver) { semanticType(t, d, i18n.T("word.insert.content"), "Note audit 42") }
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			endnote := label == "插入尾注"
			for _, item := range wordSemanticParagraph(t, m).Inlines {
				if ref, ok := item.(*docx.FootnoteRef); ok {
					semanticEqual(t, "is endnote", ref.Endnote, endnote)
					if ref.ID < 1 {
						t.Fatalf("invalid note ID %d", ref.ID)
					}
					notes := m.word.Footnotes
					if endnote {
						notes = m.word.Endnotes
					}
					blocks := notes[ref.ID]
					if len(blocks) == 0 {
						t.Fatal("reference points to missing note")
					}
					semanticEqual(t, "note body", blocks[0].(*docx.Paragraph).Text(), "Note audit 42")
					return
				}
			}
			t.Fatalf("first paragraph lost note reference, document body %q, note bodies %v/%v, inlines %T", m.word.BodyText(), m.word.Footnotes, m.word.Endnotes, wordSemanticParagraph(t, m).Inlines)
		}
		cases = append(cases, tc)
	}
	caption := semanticCase("references", "题注")
	caption.setup = func(_ *testing.T, s *Shell) { s.activeDocument().editor.InsertCaption("图", "Previous caption") }
	caption.fill = func(t *testing.T, d *ui.Driver) {
		semanticType(t, d, i18n.T("ribbon.toolbar.caption"), "Audit caption")
	}
	caption.check = func(t *testing.T, m ribbonSemanticModel) {
		caps := m.word.Captions()
		if len(caps) != 2 {
			t.Fatalf("captions = %+v", caps)
		}
		semanticEqual(t, "numbered caption", caps[1].Text, "图 2 Audit caption")
		semanticEqual(t, "unique bookmark", caps[0].Bookmark != caps[1].Bookmark, true)
	}
	cases = append(cases, caption)
	ref := semanticCase("references", "交叉引用")
	ref.setup = func(_ *testing.T, s *Shell) {
		e := s.activeDocument().editor
		e.InsertCaption("图", "Audit reference")
		e.SetCaret(docview.Pos{Path: []int{0}, Offset: 5}, false)
	}
	ref.fill = func(t *testing.T, d *ui.Driver) {
		click(t, d, a11y.RoleCombobox, i18n.T("word.caption.referenceCaption"))
		click(t, d, a11y.RoleOption, "图 1 Audit reference")
	}
	ref.check = func(t *testing.T, m ribbonSemanticModel) {
		captions := m.word.Captions()
		if len(captions) != 1 {
			t.Fatalf("captions = %+v", captions)
		}
		for _, item := range wordSemanticParagraph(t, m).Inlines {
			if f, ok := item.(*docx.Field); ok && strings.HasPrefix(f.Instruction, "REF ") {
				semanticEqual(t, "REF instruction", f.Instruction, "REF "+captions[0].Bookmark+" \\h")
				return
			}
		}
		t.Fatalf("REF field missing, document body %q, caption %v", m.word.BodyText(), captions)
	}
	cases = append(cases, ref)
	for _, tc := range []ribbonSemanticCase{semanticCase("insert", "批注"), semanticCase("review", "插入批注", "新建批注")} {
		tc.fill = func(t *testing.T, d *ui.Driver) {
			semanticType(t, d, i18n.T("word.review.commentText"), "DOC comment audit")
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			for _, comment := range m.word.Comments {
				if comment.Text == "DOC comment audit" {
					return
				}
			}
			t.Fatal("comment text missing")
		}
		cases = append(cases, tc)
	}
	return cases
}

func wordSemanticDirect() []ribbonSemanticCase {
	var cases []ribbonSemanticCase
	for _, item := range []struct{ label, east, latin string }{
		{"宋体", "SimSun", "Times New Roman"}, {"微软雅黑", "Microsoft YaHei", "Arial"}, {"黑体", "SimHei", "Arial"}, {"楷体", "KaiTi", "Times New Roman"},
		{"仿宋", "FangSong", "Times New Roman"}, {"等线", "DengXian", "Arial"}, {"Arial", "Arial", "Arial"}, {"Times New Roman", "Times New Roman", "Times New Roman"},
	} {
		tc := semanticCase("home", "字体", item.label)
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			p := wordSemanticFirstRun(t, m)
			semanticEqual(t, "East Asian font", p.FontEastAsia, item.east)
			semanticEqual(t, "Latin font", p.FontASCII, item.latin)
		}
		cases = append(cases, tc)
	}
	for _, item := range []struct {
		label string
		half  int
	}{
		{"初号　42", 84}, {"小初　36", 72}, {"一号　26", 52}, {"小一　24", 48}, {"二号　22", 44}, {"小二　18", 36},
		{"三号　16", 32}, {"小三　15", 30}, {"四号　14", 28}, {"小四　12", 24}, {"五号　10.5", 21}, {"小五　9", 18},
	} {
		tc := semanticCase("home", "字号", item.label)
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			semanticEqual(t, "half points", wordSemanticFirstRun(t, m).SizeHalfPt, item.half)
		}
		cases = append(cases, tc)
	}
	for _, item := range []struct {
		label string
		check func(*testing.T, docx.RunProps)
	}{
		{"加粗", func(t *testing.T, p docx.RunProps) { semanticEqual(t, "bold", p.Bold, true) }},
		{"倾斜", func(t *testing.T, p docx.RunProps) { semanticEqual(t, "italic", p.Italic, false) }},
		{"下划线", func(t *testing.T, p docx.RunProps) { semanticEqual(t, "underline", p.Underline, "single") }},
		{"删除线", func(t *testing.T, p docx.RunProps) { semanticEqual(t, "strike", p.Strike, true) }},
		{"上标", func(t *testing.T, p docx.RunProps) { semanticEqual(t, "superscript", p.VertAlign, "superscript") }},
		{"下标", func(t *testing.T, p docx.RunProps) { semanticEqual(t, "subscript", p.VertAlign, "subscript") }},
	} {
		tc := semanticCase("home", item.label)
		tc.check = func(t *testing.T, m ribbonSemanticModel) { item.check(t, wordSemanticFirstRun(t, m)) }
		cases = append(cases, tc)
	}
	for _, item := range []struct{ label, code string }{
		{"无", "none"}, {"单线", "single"}, {"双线", "double"}, {"粗线", "thick"}, {"点线", "dotted"}, {"波浪线", "wave"},
	} {
		tc := semanticCase("home", "下划线选项", item.label)
		tc.setup = func(_ *testing.T, s *Shell) {
			s.activeDocument().editor.FormatText(func(p *docx.RunProps) { p.Underline = "single" })
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			semanticEqual(t, "underline", wordSemanticFirstRun(t, m).Underline, item.code)
		}
		cases = append(cases, tc)
	}
	for _, item := range []struct {
		label string
		align docx.Align
	}{
		{"左对齐", "left"}, {"居中", "center"}, {"右对齐", "right"}, {"两端对齐", "both"},
	} {
		tc := semanticCase("home", item.label)
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			semanticEqual(t, "paragraph alignment", wordSemanticParagraph(t, m).Props.Align, item.align)
		}
		cases = append(cases, tc)
	}
	for _, spacing := range []float64{1, 1.15, 1.5, 2, 2.5, 3} {
		tc := semanticCase("home", "行距选项", fmt.Sprintf("%g 倍", spacing))
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			p := wordSemanticParagraph(t, m).Props
			semanticEqual(t, "spacing", p.Line, int(math.Round(spacing*240)))
			semanticEqual(t, "spacing rule", p.LineRule, docx.LineRule("auto"))
		}
		cases = append(cases, tc)
	}
	for _, item := range []struct {
		label                string
		vertical, horizontal int
	}{
		{"普通", 1440, 1803}, {"窄", 720, 720}, {"适中", 1440, 1083}, {"宽", 1440, 2880},
	} {
		tc := semanticCase("page", "页边距", item.label)
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			semanticEqual(t, "margins", m.word.Sections[0].Margins, [4]int{item.vertical, item.horizontal, item.vertical, item.horizontal})
		}
		cases = append(cases, tc)
	}
	for _, item := range []struct {
		label string
		w, h  int
	}{
		{"A4", 11906, 16838}, {"A3", 16838, 23811}, {"A5", 8391, 11906}, {"B5", 9978, 14173}, {"16 开", 10431, 14740}, {"Letter", 12240, 15840},
	} {
		tc := semanticCase("page", "纸张大小", item.label)
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			p := m.word.Sections[0]
			if p.Landscape {
				semanticEqual(t, "landscape dimensions", [2]int{p.PageWTwips, p.PageHTwips}, [2]int{item.h, item.w})
			} else {
				semanticEqual(t, "portrait dimensions", [2]int{p.PageWTwips, p.PageHTwips}, [2]int{item.w, item.h})
			}
		}
		cases = append(cases, tc)
	}
	for _, mode := range []string{"纵向", "横向"} {
		tc := semanticCase("page", "纸张方向", mode)
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			p := m.word.Sections[0]
			semanticEqual(t, "orientation", p.Landscape, mode == "横向")
			semanticEqual(t, "page dimensions agree with orientation", p.PageWTwips > p.PageHTwips, p.Landscape)
		}
		cases = append(cases, tc)
	}
	for i, label := range []string{"一栏", "两栏", "三栏"} {
		tc := semanticCase("page", "分栏", label)
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			semanticEqual(t, "columns", max(1, m.word.Sections[0].Cols), i+1)
		}
		cases = append(cases, tc)
	}
	for _, button := range []string{"水印", "背景"} {
		for _, value := range []string{"机密", "严禁复制", "草稿", "样本", "内部资料", "删除水印"} {
			path := []string{value}
			if button == "背景" {
				path = []string{"水印", value}
			}
			tc := semanticCase("page", button, path...)
			tc.check = func(t *testing.T, m ribbonSemanticModel) {
				want := value
				if value == "删除水印" {
					want = ""
				}
				semanticEqual(t, "watermark", m.word.Watermark(0, -1).Text, want)
			}
			cases = append(cases, tc)
		}
	}
	return cases
}
