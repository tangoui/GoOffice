package shell

import (
	"testing"

	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
)

func TestWordPageDropdowns(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	d := driverFor(s)
	v := s.activeDocument()
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.page"))
	for _, test := range []struct {
		button, action string
		set            func()
		check          func() bool
	}{
		{"ribbon.toolbar.columns", "doc.dropdown.moreColumns", func() { v.pageExtras.count, v.pageExtras.gap = "4", "1" },
			func() bool { return v.editor.Document.Sections[0].Cols == 4 }},
		{"doc.parity.lineNumbers", "doc.dropdown.lineOptions", func() { v.pageExtras.start, v.pageExtras.count = "3", "2" },
			func() bool { n := v.editor.Document.Sections[0].LineNumbering; return n.Start == 3 && n.CountBy == 2 }},
		{"ribbon.toolbar.background", "doc.dropdown.moreBackgroundColors", func() { v.pageExtras.value = "eacc7a" },
			func() bool { return v.editor.Document.PageBackground == "EACC7A" }},
	} {
		click(t, d, a11y.RoleButton, i18n.T(test.button))
		click(t, d, a11y.RoleMenuItem, i18n.T(test.action))
		test.set()
		d.Settle()
		click(t, d, a11y.RoleButton, i18n.T("sheet.advanced.ok"))
		if !test.check() {
			t.Errorf("menu %s did not apply its settings", test.action)
		}
	}
}

func TestWordPageThemeSchemes(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	d := driverFor(s)
	v := s.activeDocument()
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.page"))
	click(t, d, a11y.RoleButton, i18n.T("doc.parity.themes"))
	click(t, d, a11y.RoleMenuItem, i18n.T("doc.parity.themeModern"))
	click(t, d, a11y.RoleButton, i18n.T("doc.parity.themes"))
	fonts, ok := d.A11yFind(a11y.RoleMenuItem, i18n.T("doc.dropdown.themeFonts"))
	if !ok {
		t.Fatal("theme font menu missing")
	}
	d.Move(center(fonts.Bounds))
	d.Settle()
	click(t, d, a11y.RoleMenuItem, "Georgia / Times New Roman")
	theme := v.editor.Document.SmartArtTheme()
	if theme == nil || theme.MajorFont != "Georgia" || theme.Colors["accent1"].Value != "2563EB" {
		t.Fatalf("theme fonts changed other scheme properties: %+v", theme)
	}
}
