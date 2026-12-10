package shell

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/input"

	"onepage-office/internal/core/i18n"
)

func TestPDFPageDropdowns(t *testing.T) {
	s := openPDFParityFixture(t)
	d := driverFor(s)
	click(t, d, a11y.RoleTab, "页面")
	open := func(title string) {
		click(t, d, a11y.RoleButton, i18n.T("ribbon.label.options", "label", title))
	}
	open("导入页面")
	assertPDFMenuOrder(t, d, "从文档导入", "从 PDF 导入", "从 Word 导入", "从 Excel 导入", "从 PPT 导入", "从图片导入", "从 TXT 导入")
	d.Key(input.KeyEscape, 0)
	d.Settle()
	v := s.activePDF()
	before := len(v.Sizes)
	s.insertPDFBlank(v)
	d.Settle()
	open("删除页面")
	assertPDFMenuOrder(t, d, "删除页面", "删除空白页")
	click(t, d, a11y.RoleMenuItem, "删除空白页")
	click(t, d, a11y.RoleButton, "删除")
	if len(v.Sizes) != before {
		t.Fatalf("page count after deleting the blank = %d; want %d", len(v.Sizes), before)
	}
	click(t, d, a11y.RoleButton, "智能排版")
	assertPDFMenuOrder(t, d, "双页排版", "四页排版")
	click(t, d, a11y.RoleMenuItem, "双页排版")
	if len(v.Sizes) != 2 {
		t.Fatalf("two-up page count = %d", len(v.Sizes))
	}
}

func TestPDFImportsTextPagesFromFile(t *testing.T) {
	s := openPDFParityFixture(t)
	v := s.activePDF()
	path := filepath.Join(t.TempDir(), "import.txt")
	if err := os.WriteFile(path, []byte("Imported PDF test text"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := s.insertPDFDocuments(v, []string{path}); err != nil {
		t.Fatal(err)
	}
	doc := v.Session.Doc()
	if count := doc.PageCount(); count != 4 {
		t.Fatalf("page count = %d, want 4", count)
	}
	page, err := doc.Text(t.Context(), 1)
	if err != nil || !strings.Contains(strings.Join(strings.Fields(string(page.Runes)), " "), "Imported PDF test text") {
		t.Fatalf("inserted text = %q (%v)", string(page.Runes), err)
	}
}

func TestPDFCatalogDropdown(t *testing.T) {
	s := openPDFParityFixture(t)
	d := driverFor(s)
	click(t, d, a11y.RoleTab, "页面")
	click(t, d, a11y.RoleButton, i18n.T("ribbon.label.options", "label", "导入目录"))
	assertPDFMenuOrder(t, d, "生成目录", "更新目录", "删除目录")
	click(t, d, a11y.RoleMenuItem, "生成目录")
	click(t, d, a11y.RoleButton, i18n.T("sheet.advanced.ok"))
	v := s.activePDF()
	if len(v.Sizes) != 4 {
		t.Fatalf("catalog insertion left %d pages", len(v.Sizes))
	}
	click(t, d, a11y.RoleButton, i18n.T("ribbon.label.options", "label", "导入目录"))
	click(t, d, a11y.RoleMenuItem, "删除目录")
	click(t, d, a11y.RoleButton, i18n.T("sheet.advanced.ok"))
	if len(v.Sizes) != 3 {
		t.Fatalf("catalog deletion left %d pages", len(v.Sizes))
	}
}
