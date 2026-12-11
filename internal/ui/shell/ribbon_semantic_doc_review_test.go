package shell

import (
	"slices"
	"strings"
	"testing"

	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/ui/docview"
)

func wordSemanticReviewCases() []ribbonSemanticCase {
	var cases []ribbonSemanticCase
	for _, label := range []string{"保留源格式", "匹配当前格式", "粘贴", "只保留文本"} {
		tc := semanticCase("home", "粘贴", label)
		tc.setup = func(_ *testing.T, s *Shell) { s.wordClipboard.format = docx.RunProps{Bold: true, Color: "123456"} }
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			for _, item := range wordSemanticParagraph(t, m).Inlines {
				if run, ok := item.(*docx.Run); ok && strings.Contains(run.Text, "Audit clipboard") {
					semanticEqual(t, "source bold formatting", run.Props.Bold, label == "保留源格式")
					if label == "匹配当前格式" {
						semanticEqual(t, "target formatting", run.Props.Italic, true)
					}
					if label == "保留源格式" {
						semanticEqual(t, "source color", run.Props.Color, "123456")
					}
					return
				}
			}
			t.Fatal("pasted text missing")
		}
		cases = append(cases, tc)
	}
	cut := semanticCase("home", "剪切")
	cut.check = func(t *testing.T, m ribbonSemanticModel) {
		semanticEqual(t, "first selection removed", strings.Contains(wordSemanticParagraph(t, m).Text(), "Alpha"), false)
		semanticEqual(t, "remaining text intact", strings.Contains(wordSemanticParagraph(t, m).Text(), "audit text"), true)
	}
	cases = append(cases, cut)
	clear := semanticCase("home", "清除格式")
	clear.setup = func(_ *testing.T, s *Shell) {
		s.activeDocument().editor.FormatText(func(p *docx.RunProps) { p.Color, p.SizeHalfPt, p.Bold = "123456", 48, true })
	}
	clear.check = func(t *testing.T, m ribbonSemanticModel) {
		semanticEqual(t, "run reset", wordSemanticFirstRun(t, m), docx.RunProps{})
	}
	cases = append(cases, clear)
	for _, item := range []struct{ label, name, major, minor, accent string }{
		{"现代", "Modern", "Arial", "Arial", "2563EB"}, {"经典", "Classic", "Georgia", "Times New Roman", "9A3412"}, {"森林", "Forest", "Georgia", "Georgia", "166534"},
	} {
		for _, scheme := range []string{"", "颜色", "字体"} {
			path := []string{item.label}
			if scheme == "颜色" {
				path = []string{scheme, item.label}
			}
			if scheme == "字体" {
				name := item.major
				if item.major != item.minor {
					name += " / " + item.minor
				}
				path = []string{scheme, name}
			}
			tc := semanticCase("page", "主题", path...)
			tc.check = func(t *testing.T, m ribbonSemanticModel) {
				th := m.word.SmartArtTheme()
				if th == nil {
					t.Fatal("theme missing")
				}
				if scheme == "" {
					semanticEqual(t, "theme name", th.Name, item.name)
				}
				if scheme != "颜色" {
					semanticEqual(t, "heading font", th.MajorFont, item.major)
					semanticEqual(t, "body font", th.MinorFont, item.minor)
				}
				if scheme != "字体" {
					semanticEqual(t, "accent color", th.Colors["accent1"].Value, item.accent)
				}
			}
			cases = append(cases, tc)
		}
	}
	for _, label := range []string{"删除当前批注", "删除全部批注"} {
		tc := semanticCase("review", "删除批注", label)
		tc.setup = func(t *testing.T, s *Shell) {
			v := s.activeDocument()
			v.editor.SetCaret(docview.Pos{Path: []int{0}}, false)
			id := v.editor.AddComment("Other author", "Other comment")
			if id < 0 {
				t.Fatal("could not add fixture comment")
			}
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			count := 0
			if label == "删除当前批注" {
				count = 1
			}
			semanticEqual(t, "comment count", len(m.word.Comments), count)
			if count > 0 {
				semanticEqual(t, "other comment retained", m.word.Comments[0].Text, "Other comment")
			}
		}
		cases = append(cases, tc)
	}
	track := semanticCase("review", "修订", "开启修订")
	track.check = func(t *testing.T, m ribbonSemanticModel) {
		semanticEqual(t, "track changes setting", m.word.Settings.TrackChanges, true)
	}
	cases = append(cases, track)
	for _, action := range []string{"接受", "拒绝"} {
		for _, label := range []string{action + "此修订", action + " 文档中的格式修订", action + " 文档中显示的修订", action + "所有修订"} {
			tc := semanticCase("review", action, label)
			tc.check = func(t *testing.T, m ribbonSemanticModel) {
				semanticEqual(t, "revisions resolved", len(m.word.Revisions()), 0)
				semanticEqual(t, "accepted format visible", wordSemanticFirstRun(t, m).Bold, action == "接受")
			}
			cases = append(cases, tc)
		}
	}
	for _, tc := range []ribbonSemanticCase{semanticCase("insert", "插入文档"), semanticCase("insert", "附件", "插入文档")} {
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			semanticEqual(t, "imported document content", strings.Contains(m.word.BodyText(), "Generated import source"), true)
		}
		cases = append(cases, tc)
	}
	for _, tc := range []ribbonSemanticCase{semanticCase("insert", "对象"), semanticCase("insert", "附件", "对象")} {
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			attachments := m.word.Attachments()
			if len(attachments) != 1 {
				t.Fatalf("attachments = %+v", attachments)
			}
			semanticEqual(t, "embedded file name", attachments[0].Name, "source.docx")
			bytes, err := m.word.AttachmentData(attachments[0])
			if err != nil {
				t.Fatal(err)
			}
			if len(bytes) < 4 || string(bytes[:2]) != "PK" {
				t.Fatal("embedded DOCX ZIP missing")
			}
		}
		cases = append(cases, tc)
	}
	level := semanticCase("references", "目录级别", "正文文本")
	level.setup = func(_ *testing.T, s *Shell) { s.activeDocument().editor.ApplyStyle("Heading1") }
	level.check = func(t *testing.T, m ribbonSemanticModel) {
		props := wordSemanticParagraph(t, m).Props
		semanticEqual(t, "text outline level", props.OutlineLevel, 9)
		semanticEqual(t, "outline override set", props.OutlineSet, true)
	}
	cases = append(cases, level)
	for _, item := range []struct {
		label   string
		keyword string
	}{{"图", "图"}, {"表", "表"}, {"公式", "公式"}} {
		tc := semanticCase("references", "图表目录", item.label)
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			fields := wordSemanticFields(m.word, "TOC")
			want := `TOC \c "` + item.keyword + `"`
			semanticEqual(t, "caption sequence TOC", slices.Contains(fields, want), true)
		}
		cases = append(cases, tc)
	}
	for _, item := range []struct{ label, want string }{{"字体颜色", "auto"}, {"突出显示", "yellow"}} {
		tc := semanticCase("home", item.label)
		tc.setup = func(_ *testing.T, s *Shell) {
			s.activeDocument().editor.FormatText(func(p *docx.RunProps) { p.Color, p.Highlight = "7C531A", "blue" })
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			p := wordSemanticFirstRun(t, m)
			got := p.Color
			if item.label == "突出显示" {
				got = p.Highlight
			}
			semanticEqual(t, "default color", got, item.want)
		}
		cases = append(cases, tc)
	}

	return cases
}
