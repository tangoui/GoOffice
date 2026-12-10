package shell

import (
	"testing"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/input"

	"onepage-office/internal/core/kind"
	"onepage-office/internal/ui/ribbon"
	"onepage-office/internal/ui/theme"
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
			enabled, _, _ := s.reg.State(it.Action)
			if !enabled && !s.wordRibbonEnabled(it) {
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

func TestRulerIndentDragUI(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	d := driverFor(s)
	v := s.activeDocument()
	pages := v.pages()
	width := float32(pages[0].Size.W)
	x := float32(200) + (950-width)/2 + float32(pages[0].Margins.Left)
	y := float32(theme.TabBarHeight + theme.MenuBarHeight + theme.RibbonHeight + 4)
	at := geom.Pt(x, y)
	d.Inject(input.Pointer{Kind: input.Press, Button: input.ButtonLeft, Pos: at})
	d.Frame()
	if !v.ruler.active {
		t.Fatal("first-line ruler handle did not grab the pointer")
	}
	at.X += 32
	d.Inject(input.Pointer{Kind: input.Move, Pos: at})
	d.Frame()
	if got := v.ruler.x; got == 0 {
		t.Fatal("drag did not move the handle")
	}
	d.Inject(input.Pointer{Kind: input.Release, Button: input.ButtonLeft, Pos: at})
	d.Settle()
	if got := v.editor.CurrentParagraph().IndentFirstTwips; got != 640 {
		t.Fatalf("drag committed %d twips, want 640", got)
	}
}
