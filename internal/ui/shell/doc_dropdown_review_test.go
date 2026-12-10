package shell

import (
	"testing"

	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
)

func TestWordReviewDropdowns(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	d := driverFor(s)
	v := s.activeDocument()
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.review"))
	click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.compare"))
	for _, key := range []string{"ribbon.toolbar.compare", "doc.dropdown.compareOther"} {
		if _, ok := d.A11yFind(a11y.RoleMenuItem, i18n.T(key)); !ok {
			t.Fatalf("comparison menu lacks %q", key)
		}
	}
	click(t, d, a11y.RoleMenuItem, i18n.T("ribbon.toolbar.compare"))
	if !v.review.compare.open {
		t.Fatal("comparison menu did not open its dialog")
	}
	v.review.compare.open = false
	d.Settle()
	click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.trackChanges"))
	click(t, d, a11y.RoleMenuItem, i18n.T("doc.dropdown.changeAuthor"))
	v.review.authorName = "Editor"
	d.Settle()
	click(t, d, a11y.RoleButton, i18n.T("sheet.advanced.ok"))
	if v.editor.Document.RevisionAuthor() != "Editor" {
		t.Fatal("revision user name did not change")
	}
	click(t, d, a11y.RoleButton, i18n.T("doc.dropdown.documentView"))
	click(t, d, a11y.RoleMenuItem, i18n.T("ribbon.toolbar.twoPages"))
	if !v.wordViewFlags.twoPages {
		t.Fatal("two page view did not activate")
	}
}
