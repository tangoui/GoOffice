package shell

import (
	"testing"

	"github.com/tangoui/tango/ui/a11y"

	"gooffice/internal/kind"
	"gooffice/internal/ribbon"
)

func TestEveryDocHomeCommandWired(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	driver := driverFor(s)
	_ = driver
	var visit func([]ribbon.Item)
	visit = func(items []ribbon.Item) {
		for _, it := range items {
			if it.Kind == ribbon.Row || it.Kind == ribbon.Stack {
				visit(it.Children)
				continue
			}
			switch it.Kind {
			case ribbon.Separator, ribbon.Gallery:
				continue
			}
			if it.Label == "查找替换" || it.Label == "文字工具" || it.Label == "排版" {
				continue // Separate command groups.
			}
			if !s.wordRibbonEnabled(it) {
				t.Errorf("home button %q has no document action", it.Label)
			}
		}
	}
	visit(ribbon.For(kind.DOC)[0].Items)
	click(t, driver, a11y.RoleButton, "标题 1")
	if got := s.activeDocument().editor.Paragraph(s.activeDocument().editor.Selection.Focus).Props.StyleID; got != "Heading1" {
		t.Fatalf("gallery selected %q", got)
	}
}
