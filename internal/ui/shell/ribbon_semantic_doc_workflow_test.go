package shell

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/ooxml/smartart"
	"onepage-office/internal/ui/docview"
)

func wordSemanticWorkflowCases() []ribbonSemanticCase {
	var cases []ribbonSemanticCase
	table := semanticCase("insert", "表格", "将文字转换成表格")
	table.setup = func(_ *testing.T, s *Shell) {
		v := newWordDocument()
		s.ws.Active().Payload = v
		v.editor.Paste("Name,Amount\nPear,17")
		v.editor.SelectAll()
	}
	table.fill = func(t *testing.T, d *ui.Driver) {
		click(t, d, a11y.RoleCombobox, i18n.T("doc.dropdown.separator"))
		click(t, d, a11y.RoleOption, ",")
	}
	table.check = func(t *testing.T, m ribbonSemanticModel) {
		converted := wordSemanticTable(t, m)
		semanticEqual(t, "row count", len(converted.Rows), 2)
		for row, values := range [2][2]string{{"Name", "Amount"}, {"Pear", "17"}} {
			if row >= len(converted.Rows) || len(converted.Rows[row].Cells) != 2 {
				t.Fatalf("row %d does not have two cells", row)
			}
			for col, want := range values {
				got := converted.Rows[row].Cells[col].Blocks[0].(*docx.Paragraph).Text()
				semanticEqual(t, "cell text", got, want)
			}
		}
	}
	cases = append(cases, table)
	diagram := semanticCase("insert", "智能图形")
	labels := [3]string{"Intake", "Review", "Ship"}
	diagram.fill = func(t *testing.T, d *ui.Driver) {
		for i, value := range labels {
			semanticType(t, d, fmt.Sprintf(i18n.T("doc.parity.processStep"), i+1), value)
		}
	}
	diagram.check = func(t *testing.T, m ribbonSemanticModel) {
		for _, block := range m.word.Body {
			p, ok := block.(*docx.Paragraph)
			if !ok {
				continue
			}
			for _, item := range p.Inlines {
				if img, ok := item.(*docx.Image); ok && img.SmartArt != nil {
					semanticEqual(t, "diagram type", img.SmartArt.Template(), smartart.Process)
					content := img.SmartArt.Text()
					if len(content) != 3 {
						t.Fatalf("diagram labels = %v", content)
					}
					for i, label := range content {
						semanticEqual(t, "diagram label", label.Value, labels[i])
					}
					return
				}
			}
		}
		t.Fatal("inserted diagram missing")
	}
	cases = append(cases, diagram)
	for _, label := range []string{"上一条尾注", "下一条尾注"} {
		tc := semanticCase("references", label)
		next := label == "下一条尾注"
		tc.setup = func(_ *testing.T, s *Shell) {
			e := s.activeDocument().editor
			e.SetCaret(docview.Pos{Path: []int{0}, Offset: 2}, false)
			e.InsertNote(true, "first endnote")
			e.SetCaret(docview.Pos{Path: []int{1}, Offset: 2}, false)
			e.InsertNote(true, "second endnote")
			start := e.NoteAnchors()[0]
			if !next {
				start = e.NoteAnchors()[1]
			}
			e.SetCaret(start.Pos, false)
		}
		tc.checkUI = func(t *testing.T, s *Shell, _ *ui.Driver) {
			e := s.activeDocument().editor
			want := e.NoteAnchors()[0].Pos
			if next {
				want = e.NoteAnchors()[1].Pos
			}
			semanticEqual(t, "endnote caret", docview.Compare(e.Selection.Focus, want), 0)
		}
		cases = append(cases, tc)
	}
	merge := semanticCase("references", "邮件合并")
	merge.setup = func(t *testing.T, s *Shell) {
		e := s.activeDocument().editor
		e.SetCaret(docview.Pos{Path: []int{0}}, false)
		e.InsertInline(docx.NewMergeField("Name", docx.RunProps{}))
		path := filepath.Join(t.TempDir(), "recipients.csv")
		if err := os.WriteFile(path, []byte("Name,Department\nTaylor,Sales\nMorgan,Engineering\n"), 0600); err != nil {
			t.Fatal(err)
		}
		s.docSave.mergePick = func() (string, error) { return path, nil }
	}
	merge.fill = func(t *testing.T, d *ui.Driver) {
		semanticDialogButton(t, d, i18n.T("m6d.selectRecipients"))
		semanticType(t, d, i18n.T("m6d.filterRecipients"), "Engineering")
	}
	merge.confirm = i18n.T("m6d.mergeNewDoc")
	merge.check = func(t *testing.T, m ribbonSemanticModel) {
		body := m.word.BodyText()
		semanticEqual(t, "recipient matches", strings.Contains(body, "Morgan"), true)
		semanticEqual(t, "excluded recipient", strings.Contains(body, "Taylor"), false)
	}
	cases = append(cases, merge)
	count := semanticCase("review", "字数统计")
	count.setup = func(_ *testing.T, s *Shell) {
		v := newWordDocument()
		s.ws.Active().Payload = v
		v.editor.Type("Hello world 中文", time.Time{})
	}
	count.fill = func(t *testing.T, d *ui.Driver) {
		for _, value := range []string{"4", "2", "12", "14"} {
			if _, ok := d.FindText(value); !ok {
				t.Errorf("word count output missing %q", value)
			}
		}
	}
	count.confirm, count.cancel = i18n.T("shell.commands.close"), i18n.T("shell.commands.close")
	count.checkUI = func(t *testing.T, s *Shell, _ *ui.Driver) {
		stats := s.activeDocument().editor.WordCount()
		semanticEqual(t, "CJK and western words", [3]int{stats.Words, stats.CJK, stats.Western}, [3]int{4, 2, 2})
	}
	cases = append(cases, count)
	for _, tc := range []ribbonSemanticCase{
		semanticCase("review", "拼写检查", "拼写检查"),
		semanticCase("tools", "效率工具", "校对服务", "拼写检查"),
	} {
		tc.setup = func(_ *testing.T, s *Shell) {
			v := newWordDocument()
			s.ws.Active().Payload = v
			v.editor.Type("mispeling word", time.Time{})
		}
		tc.fill = func(t *testing.T, d *ui.Driver) {
			semanticType(t, d, i18n.T("word.spelling.replaceWith"), "spelling")
		}
		tc.submit = func(t *testing.T, d *ui.Driver, apply bool) {
			if apply {
				semanticDialogButton(t, d, i18n.T("word.spelling.change"))
			}
			semanticDialogButton(t, d, i18n.T("shell.commands.close"))
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			semanticEqual(t, "corrected sentence", wordSemanticParagraph(t, m).Text(), "spelling word")
		}
		cases = append(cases, tc)
	}
	author := semanticCase("review", "修订", "修改用户名…")
	author.fill = func(t *testing.T, d *ui.Driver) {
		semanticType(t, d, i18n.T("shell.properties.author"), "Audit Author")
	}
	author.checkUI = func(t *testing.T, s *Shell, _ *ui.Driver) {
		semanticEqual(t, "revision author", s.activeDocument().editor.Document.RevisionAuthor(), "Audit Author")
	}
	author.checkCancel = func(t *testing.T, s *Shell) {
		semanticEqual(t, "revision author after cancel", s.activeDocument().editor.Document.RevisionAuthor(), "")
	}
	cases = append(cases, author)
	speech := semanticCase("review", "朗读", "显示朗读工具栏")
	speech.checkUI = func(t *testing.T, s *Shell, _ *ui.Driver) {
		semanticEqual(t, "speech toolbar shown", s.activeDocument().speech.open, true)
	}
	return append(cases, speech)
}
