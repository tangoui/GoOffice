package shell

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"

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
