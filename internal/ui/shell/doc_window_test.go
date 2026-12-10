package shell

import (
	"path/filepath"
	"testing"

	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/workspace"
)

func TestWordRibbonWindows(t *testing.T) {
	first, second := newTestShell(t, kind.DOC), newTestShell(t, kind.Home)
	first.pptWindows.open = func(doc *workspace.Doc) {
		if !second.shareWordWindow(doc) {
			t.Fatal("new Word window did not attach the shared document")
		}
	}
	arranged := false
	first.pptWindows.arrange = func(doc *workspace.Doc) { arranged = doc == second.ws.Active() }
	d := driverFor(first)
	tab := first.ws.Active()
	primary := first.activeDocument()
	primary.editor.Paste("Unsaved ")
	first.wordChanged(primary)
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.view"))
	click(t, d, a11y.RoleButton, i18n.T("slides.parity.newWindow"))
	click(t, d, a11y.RoleButton, i18n.T("slides.parity.arrangeWindows"))
	click(t, d, a11y.RoleMenuItem, i18n.T("doc.dropdown.tileHorizontal"))
	secondary := second.activeDocument()
	if !arranged || secondary == primary || secondary.editor != primary.editor || tab.ViewCount() != 2 {
		t.Fatal("Word windows do not share edits with independent views")
	}
	secondary.scrollY = 81
	if primary.scrollY == secondary.scrollY {
		t.Fatal("shared Word windows must scroll separately")
	}
	secondary.editor.Paste("text")
	second.wordChanged(secondary)
	first.close(tab.ID)
	if first.closeOpen || tab.ViewCount() != 1 || second.allowPPTWindowClose() {
		t.Fatal("only the last window should prompt to save")
	}
	path := filepath.Join(t.TempDir(), "shared.docx")
	second.docSave.pick = func(string) (string, error) { return path, nil }
	later := driverFor(second)
	click(t, later, a11y.RoleButton, i18n.T("shell.commands.save"))
	saved, err := docx.Open(t.Context(), path)
	if err != nil || saved.BodyText() != "Unsaved text" || tab.ViewCount() != 0 {
		t.Fatalf("last window did not save shared changes: %v", err)
	}
}
