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
	"onepage-office/internal/core/kind"
	"onepage-office/internal/ui/ribbon"
)

func TestWordDropdownAudit(t *testing.T) {
	dir := os.Getenv("ONEPAGE_DOC_DROPDOWN_AUDIT")
	if dir == "" {
		t.Skip("ONEPAGE_DOC_DROPDOWN_AUDIT is unset")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	menuDir := filepath.Join(dir, "menus")
	if err := os.MkdirAll(menuDir, 0755); err != nil {
		t.Fatal(err)
	}
	s := newTestShell(t, kind.DOC)
	d := ui.NewDriver(s.Draw, ui.DriverOptions{Width: 1760, Height: 1100, Accessibility: true})
	defer d.Runner().Close()
	d.Settle()
	v := s.activeDocument()
	v.editor.InsertTable(3, 3, false)
	if !s.insertWordIcon(v, "star") {
		t.Fatal("could not initialize picture tools")
	}
	d.Settle()
	var output strings.Builder
	output.WriteString("# 一页办公文字功能区菜单\n")
	for _, tab := range s.wordTabs(s.ws.Active()) {
		tabID := strings.TrimPrefix(tab.Name, "ribbon.tab.")
		fmt.Fprintf(&output, "\n## %s [%s]\n", i18n.T(tab.Name), tabID)
		for i, name := range wordAuditDropdowns(tab.Items) {
			v.insert.tablePicker = false
			d.Key(input.KeyEscape, 0)
			d.Settle()
			click(t, d, a11y.RoleTab, i18n.T(tab.Name))
			fmt.Fprintf(&output, "### %s\n", name)
			trigger, ok := d.A11yFind(a11y.RoleButton, name)
			if !ok {
				if more, found := d.A11yFind(a11y.RoleButton, i18n.T("ribbonview.moreCommands")); found {
					d.Click(center(more.Bounds))
					d.Settle()
					trigger, ok = d.A11yFind(a11y.RoleButton, name)
				}
			}
			if !ok {
				output.WriteString("  [按钮未暴露]\n")
				continue
			}
			d.Click(center(trigger.Bounds))
			d.Settle()
			if err := d.SavePNG(filepath.Join(menuDir, fmt.Sprintf("%s-%02d.png", tabID, i+1))); err != nil {
				t.Fatal(err)
			}
			if menus := d.A11yFindAll(a11y.RoleMenu, ""); len(menus) > 0 {
				wordAuditMenu(t, d, menus[0].ID, &output, 1)
			} else if v.insert.tablePicker {
				output.WriteString("  [插入表格网格]\n")
			} else {
				output.WriteString("  [没有打开可读菜单]\n")
			}
			d.Key(input.KeyEscape, 0)
			d.Key(input.KeyEscape, 0)
			d.Settle()
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "onepage-dropdowns.txt"), []byte(output.String()), 0644); err != nil {
		t.Fatal(err)
	}
}

func wordAuditDropdowns(items []ribbon.Item) []string {
	var labels []string
	for _, item := range items {
		switch {
		case item.Kind == ribbon.Gallery:
			labels = append(labels, i18n.T("word.commands.moreStyles"))
		case item.Kind == ribbon.Tiny && (item.Dropdown || item.Action == "exec:underline"):
			labels = append(labels, i18n.T("ribbon.label.options", "label", item.Label))
		case item.Dropdown || item.Kind == ribbon.Select:
			labels = append(labels, item.Label)
		}
		labels = append(labels, wordAuditDropdowns(item.Children)...)
	}
	return labels
}

func wordAuditMenu(t *testing.T, d *ui.Driver, id a11y.NodeID, output *strings.Builder, depth int) {
	t.Helper()
	menu := d.AccessibilityTree().Node(id)
	if menu == nil {
		return
	}
	for _, childID := range menu.Children {
		child := d.AccessibilityTree().Node(childID)
		if child == nil {
			continue
		}
		indent := strings.Repeat("  ", depth)
		switch child.Role {
		case a11y.RoleSeparator:
			fmt.Fprintln(output, indent+"---")
		case a11y.RoleMenuItem, a11y.RoleMenuItemRadio:
			fmt.Fprintf(output, "%s- %s", indent, child.Name)
			if child.States.Has(a11y.Disabled) {
				output.WriteString(" [禁用]")
			}
			fmt.Fprintln(output)
			if child.States.Has(a11y.HasPopup) && !child.States.Has(a11y.Disabled) {
				d.Move(center(child.Bounds))
				d.Settle()
				if opened := d.AccessibilityTree().Node(childID); opened != nil && opened.Controls != 0 && opened.Controls != id {
					wordAuditMenu(t, d, opened.Controls, output, depth+1)
				}
			}
		default:
			if len(child.Children) > 0 {
				wordAuditMenu(t, d, childID, output, depth)
			}
		}
	}
}
