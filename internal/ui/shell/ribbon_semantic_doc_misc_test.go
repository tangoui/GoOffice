package shell

import (
	"bytes"
	"image/png"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/input"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/docx"
)

func wordSemanticMiscCases() []ribbonSemanticCase {
	var cases []ribbonSemanticCase
	for _, tab := range []string{"insert", "page"} {
		for _, label := range []string{"横向", "纵向"} {
			tc := semanticCase(tab, "空白页", label)
			tc.setup = func(_ *testing.T, s *Shell) {
				s.activeDocument().editor.EditSections(func(sections []docx.Section) []docx.Section {
					sections[0].Landscape = false
					sections[0].PageWTwips, sections[0].PageHTwips = 12240, 15840
					return sections
				})
			}
			tc.check = func(t *testing.T, m ribbonSemanticModel) {
				if label == "横向" {
					semanticEqual(t, "three consecutive sections", len(m.word.Sections), 3)
					if len(m.word.Sections) == 3 {
						for i, sec := range m.word.Sections {
							semanticEqual(t, "section orientation", sec.Landscape, i == 1)
						}
					}
				} else {
					types := 0
					for _, item := range wordSemanticParagraph(t, m).Inlines {
						if run, ok := item.(*docx.Run); ok {
							for _, kind := range run.BreakTypes {
								if kind == "page" {
									types++
								}
							}
						}
					}
					semanticEqual(t, "breaks around blank page", types, 2)
				}
			}
			cases = append(cases, tc)
		}
	}
	for _, item := range []struct{ label, mode string }{{"无", ""}, {"下沉", "drop"}, {"悬挂", "margin"}} {
		tc := semanticCase("insert", "首字下沉", item.label)
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			p := wordSemanticParagraph(t, m)
			semanticEqual(t, "drop-cap mode", p.Props.DropCap, item.mode)
			if item.mode != "" {
				semanticEqual(t, "initial letter", p.Text(), "A")
				semanticEqual(t, "drop-cap lines", p.Props.DropCapLines, 3)
			}
		}
		cases = append(cases, tc)
	}
	for _, tc := range []ribbonSemanticCase{semanticCase("insert", "日期"), semanticCase("insert", "符号", "日期")} {
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			format := "format.date"
			if tc.button == "符号" {
				format = "word.insert.january22006"
			}
			semanticEqual(t, "inserted local date", strings.Contains(m.word.BodyText(), time.Now().Format(i18n.T(format))), true)
		}
		cases = append(cases, tc)
	}
	image := semanticCase("insert", "图片", "本机图片…")
	image.check = func(t *testing.T, m ribbonSemanticModel) {
		p := wordSemanticParagraph(t, m)
		count := 0
		for _, i := range p.Inlines {
			if img, ok := i.(*docx.Image); ok {
				count++
				im, err := png.DecodeConfig(bytes.NewReader(m.word.ImageData(img)))
				if err != nil {
					t.Fatal(err)
				}
				semanticEqual(t, "image pixels", [2]int{im.Width, im.Height}, [2]int{32, 24})
			}
		}
		semanticEqual(t, "inserted an additional picture", count, 2)
	}
	cases = append(cases, image)
	for _, tc := range []ribbonSemanticCase{
		semanticCase("page", "目录", "更新目录"), semanticCase("references", "目录", "更新目录"), semanticCase("references", "更新目录"),
	} {
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			for _, b := range m.word.Body {
				if p, ok := b.(*docx.Paragraph); ok {
					for _, in := range p.Inlines {
						if f, ok := in.(*docx.Field); ok && strings.HasPrefix(f.Instruction, `TOC \c`) {
							semanticEqual(t, "updated caption in figure list", strings.Contains(p.Text(), "Updated caption"), true)
							return
						}
					}
				}
			}
			t.Fatal("figure list missing")
		}
		cases = append(cases, tc)
	}
	for _, label := range []string{"插入索引", "更新索引"} {
		tc := semanticCase("references", label)
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			semanticEqual(t, "INDEX field", slices.Contains(wordSemanticFields(m.word, "INDEX"), "INDEX"), true)
			if label == "更新索引" {
				semanticEqual(t, "index refreshed", strings.Contains(m.word.BodyText(), "Audit entry"), true)
			}
		}
		cases = append(cases, tc)
	}
	index := semanticCase("references", "标记索引项")
	index.fill = func(t *testing.T, d *ui.Driver) { semanticType(t, d, i18n.T("doc.parity.indexTerm"), "AUDIT topic") }
	index.check = func(t *testing.T, m ribbonSemanticModel) {
		semanticEqual(t, "index entry instruction", slices.Contains(wordSemanticFields(m.word, "XE"), `XE "AUDIT topic"`), true)
	}
	cases = append(cases, index)
	number := semanticCase("insert", "页眉页脚", "页码", "插入页码")
	number.fill = func(t *testing.T, d *ui.Driver) { semanticType(t, d, i18n.T("word.insert.content"), "Audit page") }
	number.check = func(t *testing.T, m ribbonSemanticModel) {
		blocks := m.word.Footers[m.word.Sections[0].FooterRefs["default"]]
		if len(blocks) == 0 {
			t.Fatal("footer missing")
		}
		p := blocks[0].(*docx.Paragraph)
		semanticEqual(t, "footer page prefix", strings.Contains(p.Text(), "Audit page"), true)
		semanticEqual(t, "page number field", slices.ContainsFunc(p.Inlines, func(in docx.Inline) bool { f, ok := in.(*docx.Field); return ok && f.Instruction == "PAGE" }), true)
	}
	cases = append(cases, number)
	table := semanticCase("insert", "表格", "插入表格…")
	table.fill = func(t *testing.T, d *ui.Driver) {
		click(t, d, a11y.RoleButton, i18n.T("word.insert.insertTable2"))
		for _, f := range []struct{ label, value string }{{"word.insert.numberOfColumns", "2"}, {"word.insert.numberOfRows", "5"}} {
			n, ok := d.A11yFind(a11y.RoleSpinButton, i18n.T(f.label))
			if !ok {
				t.Fatalf("numeric input missing: %s", f.label)
			}
			d.Click(center(n.Bounds))
			d.Key(input.KeyHome, 0)
			d.Key(input.KeyEnd, input.ModShift)
			d.Type(f.value)
		}
	}
	table.check = func(t *testing.T, m ribbonSemanticModel) {
		if !slices.ContainsFunc(m.word.Body, func(b docx.Block) bool {
			got, ok := b.(*docx.Table)
			return ok && len(got.Rows) == 5 && len(got.Grid) == 2
		}) {
			t.Fatal("requested 5x2 table missing")
		}
	}
	cases = append(cases, table)
	for _, item := range []struct{ label, pattern, layout string }{
		{"日期", `^\d{4}/\d{2}/\d{2}$`, "2006/01/02"},
		{"时间", `^\d{2}:\d{2}$`, "15:04"},
		{"日期和时间", `^\d{4}/\d{2}/\d{2} \d{2}:\d{2}$`, "2006/01/02 15:04"},
	} {
		tc := semanticCase("insert", "文档部件", "日期和时间", "pattern:"+item.pattern)
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			text := m.word.BodyText()
			now := time.Now()
			if !strings.Contains(text, now.Format(item.layout)) && !strings.Contains(text, now.Add(-time.Minute).Format(item.layout)) {
				t.Errorf("%s missing from %q", item.label, text)
			}
		}
		cases = append(cases, tc)
	}

	return cases
}
