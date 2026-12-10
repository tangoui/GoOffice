package shell

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/input"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/ui/layout"
)

func TestWordParityRibbonCommands(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	d := ui.NewDriver(s.Draw, ui.DriverOptions{Width: 1760, Height: 850, Accessibility: true})
	d.Settle()
	v := s.activeDocument()

	click(t, d, a11y.RoleButton, i18n.T("word.review.replace"))
	if !v.review.findOpen || v.review.findTab != 1 {
		t.Fatal("Replace did not open its own tab")
	}
	v.review.findOpen = false
	d.Settle()

	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.page"))
	click(t, d, a11y.RoleButton, i18n.T("m6d.manuscript"))
	if !v.chinese.open || v.chinese.action != "grid" {
		t.Fatal("Manuscript grid did not open")
	}
	v.chinese.open = false
	d.Settle()

	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.references"))
	click(t, d, a11y.RoleButton, i18n.T("m6d.mailMerge"))
	if !v.merge.open {
		t.Fatal("Mail merge did not open")
	}
	v.merge.open = false
	d.Settle()

	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.review"))
	click(t, d, a11y.RoleButton, i18n.T("doc.parity.reviewDisplay"))
	click(t, d, a11y.RoleMenuItem, i18n.T("word.review.original"))
	if v.review.mode != layout.Original {
		t.Fatal("Original revision display did not activate")
	}

	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.tools"))
	click(t, d, a11y.RoleButton, i18n.T("policy.macros"))
	if !s.macros.open {
		t.Fatal("Macro manager did not open")
	}
}

func TestWordParityParagraphAndView(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	d := ui.NewDriver(s.Draw, ui.DriverOptions{Width: 1760, Height: 850, Accessibility: true})
	d.Settle()
	v := s.activeDocument()
	v.editor.Paste("First line")
	d.Settle()
	click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.shading"))
	click(t, d, a11y.RoleMenuItem, i18n.T("word.appearance.lightBlue"))
	click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.border"))
	click(t, d, a11y.RoleMenuItem, i18n.T("doc.parity.bottomBorder"))
	click(t, d, a11y.RoleButton, i18n.T("doc.parity.editMarks"))
	props := v.editor.CurrentParagraph()
	if props.Shading != "DBEAFE" || props.Borders["bottom"].Style != "single" || !v.wordViewFlags.editMarks {
		t.Fatalf("paragraph formatting or editing marks missing: %+v", props)
	}

	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.references"))
	click(t, d, a11y.RoleButton, i18n.T("doc.parity.tocLevel"))
	click(t, d, a11y.RoleMenuItem, "2 级")
	if headings := v.editor.Layout.Headings; len(headings) != 1 || headings[0].Level != 2 {
		t.Fatalf("TOC level did not reach the layout: %v", headings)
	}
	click(t, d, a11y.RoleButton, i18n.T("doc.parity.noteSeparator"))
	if v.wordViewFlags.noteSeparator {
		t.Fatal("note separator did not toggle off")
	}

	v.editor.InsertBreak("page")
	v.editor.Paste("Second page")
	d.Settle()
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.view"))
	click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.twoPages"))
	pages := v.pageGeometry.positions
	if len(pages) != 2 || pages[0].y != pages[1].y || pages[0].x+pages[0].w >= pages[1].x {
		t.Fatalf("pages are not side by side: %+v", pages)
	}
	click(t, d, a11y.RoleButton, i18n.T("doc.parity.eyeProtection"))
	click(t, d, a11y.RoleButton, i18n.T("doc.parity.tableGridlines"))
	if !v.wordViewFlags.eyeProtection || v.wordViewFlags.tableGuides {
		t.Fatalf("view toggles = %+v", v.wordViewFlags)
	}
	click(t, d, a11y.RoleButton, i18n.T("doc.parity.fullScreen"))
	if _, ok := d.A11yFind(a11y.RoleButton, i18n.T("doc.parity.exitFullScreen")); !ok {
		t.Fatal("full-screen controls missing")
	}
	d.Key(input.KeyEscape, 0)
	d.Settle()
	if v.wordViewFlags.fullScreen {
		t.Fatal("Esc did not exit full-screen mode")
	}
}

func TestWordParityRibbonScreenshots(t *testing.T) {
	dir := os.Getenv("ONEPAGE_DOC_RIBBON_SCREENSHOTS")
	if dir == "" {
		t.Skip("ONEPAGE_DOC_RIBBON_SCREENSHOTS is unset")
	}
	s := newTestShell(t, kind.DOC)
	d := ui.NewDriver(s.Draw, ui.DriverOptions{Width: 1760, Height: 850, Accessibility: true})
	d.Settle()
	for _, tab := range []string{"home", "insert", "page", "references", "review", "view", "tools"} {
		click(t, d, a11y.RoleTab, i18n.T("ribbon.tab."+tab))
		if err := d.SavePNG(filepath.Join(dir, tab+".png")); err != nil {
			t.Fatal(err)
		}
	}
}
