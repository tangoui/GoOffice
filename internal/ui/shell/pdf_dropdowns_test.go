package shell

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/input"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/ui/ribbon"
)

func TestCapturePDFDropdowns(t *testing.T) {
	dir := os.Getenv("ONEPAGE_PDF_DROPDOWN_CAPTURE")
	if dir == "" {
		t.Skip("explicit offline dropdown capture")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}

	s := openPDFParityFixture(t)
	d := ui.NewDriver(s.Draw, ui.DriverOptions{Width: 1960, Height: 940, Accessibility: true})
	d.Settle()
	var dump strings.Builder
	menus := 0
	for i, tab := range s.wordTabs(s.ws.Active()) {
		tabName := i18n.T(tab.Name)
		click(t, d, a11y.RoleTab, tabName)
		base := fmt.Sprintf("%02d-%s", i+1, tabName)
		if err := d.SavePNG(filepath.Join(dir, base+".png")); err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&dump, "## %s\n", tabName)
		for _, item := range pdfDropdownButtons(tab.Items) {
			menus++
			name := item.Label
			hit := name
			if item.Kind == ribbon.Tiny {
				hit = i18n.T("ribbon.label.options", "label", name)
			}
			click(t, d, a11y.RoleButton, hit)
			roots := d.A11yFindAll(a11y.RoleMenu, "")
			if len(roots) != 1 {
				t.Fatalf("%s › %s opened %d menu panels, want 1", tabName, name, len(roots))
			}
			fmt.Fprintf(&dump, "### %s▾\n", name)
			path := filepath.Join(dir, fmt.Sprintf("%s-%02d", base, menus))
			capturePDFMenu(t, d, roots[0].ID, "", path, &dump)
			d.Key(input.KeyEscape, 0)
			d.Settle()
		}
		fmt.Fprintln(&dump)
	}
	if menus == 0 {
		t.Fatal("PDF ribbon has no dropdowns")
	}
	if err := os.WriteFile(filepath.Join(dir, "onepage-dropdowns.txt"), []byte(dump.String()), 0644); err != nil {
		t.Fatal(err)
	}
}

func pdfDropdownButtons(items []ribbon.Item) []ribbon.Item {
	var out []ribbon.Item
	for _, item := range items {
		if item.Dropdown || item.Kind == ribbon.Select {
			out = append(out, item)
		}
		out = append(out, pdfDropdownButtons(item.Children)...)
	}
	return out
}

func capturePDFMenu(t *testing.T, d *ui.Driver, panel a11y.NodeID, indent, path string, dump *strings.Builder) {
	t.Helper()
	if err := d.SavePNG(path + ".png"); err != nil {
		t.Fatal(err)
	}
	tree := d.AccessibilityTree()
	for i, row := range pdfMenuRows(tree, panel) {
		switch row.Role {
		case a11y.RoleGroup:
			fmt.Fprintln(dump, indent+"  ["+row.Name+"]")
		case a11y.RoleSeparator:
			fmt.Fprintln(dump, indent+"  ---")
		case a11y.RoleMenuItem, a11y.RoleMenuItemRadio:
			marker := ""
			if row.States.Has(a11y.Disabled) {
				marker = " [禁用]"
			}
			fmt.Fprintf(dump, "%s  - %s%s\n", indent, row.Name, marker)
			if row.States.Has(a11y.HasPopup) {
				if err := d.PerformAction(row.ID, a11y.Expand, ""); err != nil {
					t.Fatal(err)
				}
				d.Settle()
				child := d.AccessibilityTree().Node(row.ID).Controls
				if child == 0 {
					t.Fatalf("submenu %q did not open", row.Name)
				}
				capturePDFMenu(t, d, child, indent+"  ", fmt.Sprintf("%s-%d", path, i+1), dump)
				d.Key(input.KeyLeft, 0)
				d.Settle()
			}
		}
	}
}

func pdfMenuRows(tree *a11y.Tree, panel a11y.NodeID) []*a11y.Node {
	var rows []*a11y.Node
	for _, id := range tree.Node(panel).Children {
		row := tree.Node(id)
		rows = append(rows, row)
		if row.Role == a11y.RoleGroup {
			rows = append(rows, pdfMenuRows(tree, id)...)
		}
	}
	return rows
}

func TestPDFHomeReadingDropdowns(t *testing.T) {
	s := openPDFParityFixture(t)
	d := driverFor(s)
	click(t, d, a11y.RoleButton, "背景色")
	assertPDFMenuOrder(t, d, "默认", "日间模式", "夜间模式", "护眼绿", "羊皮纸")
	click(t, d, a11y.RoleMenuItem, "夜间模式")
	if !s.activePDF().reader.night || s.activePDF().Session.Dirty() {
		t.Fatal("night mode must change only the page view")
	}
	click(t, d, a11y.RoleButton, "自动滚动")
	assertPDFMenuOrder(t, d, "-2×", "-1×", "+1×", "+2×", "---", "停止滚动")
}

func assertPDFMenuOrder(t *testing.T, d *ui.Driver, want ...string) {
	t.Helper()
	panel, ok := d.A11yFind(a11y.RoleMenu, "")
	if !ok {
		t.Fatal("menu did not open")
	}
	var got []string
	for _, row := range pdfMenuRows(d.AccessibilityTree(), panel.ID) {
		switch row.Role {
		case a11y.RoleSeparator:
			got = append(got, "---")
		case a11y.RoleMenuItem, a11y.RoleMenuItemRadio:
			got = append(got, row.Name)
		}
	}
	start := 0
	for _, item := range got {
		if start < len(want) && item == want[start] {
			start++
		}
	}
	if start != len(want) {
		t.Fatalf("menu rows = %q, missing ordered rows %q", got, want[start:])
	}
}

func TestPDFCommentsDropdowns(t *testing.T) {
	s := openPDFParityFixture(t)
	d := driverFor(s)
	click(t, d, a11y.RoleTab, "批注")
	click(t, d, a11y.RoleButton, "添加批注")
	assertPDFMenuOrder(t, d, "高亮", "区域高亮", "画笔", "打字机", "文本框", "形状", "便签", "下划线", "删除线")
	click(t, d, a11y.RoleMenuItem, "区域高亮")
	if pdfTool(s.activePDF()) != "areaHighlight" {
		t.Fatal("area highlight tool did not activate")
	}
	click(t, d, a11y.RoleButton, "批注管理")
	assertPDFMenuOrder(t, d, "显示批注", "筛选批注", "导出批注", "导入批注")
	click(t, d, a11y.RoleMenuItem, "显示批注")
	if !s.activePDF().HideAnnots {
		t.Fatal("annotations are still visible")
	}
	click(t, d, a11y.RoleButton, "自动滚动")
	assertPDFMenuOrder(t, d, "-2×", "-1×", "+1×", "+2×")
}
