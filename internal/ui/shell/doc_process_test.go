package shell

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/docx"
)

func TestWordProcessDiagramRibbon(t *testing.T) {
	s := newTestShell(t, kind.DOC)
	d := driverFor(s)
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.insert"))
	if _, visible := d.A11yFind(a11y.RoleButton, i18n.T("doc.parity.smartArt")); !visible {
		click(t, d, a11y.RoleButton, i18n.T("ribbonview.moreCommands"))
	}
	click(t, d, a11y.RoleButton, i18n.T("doc.parity.smartArt"))
	for i, step := range []string{"Plan", "Build", "Review"} {
		click(t, d, a11y.RoleTextbox, fmt.Sprintf(i18n.T("doc.parity.processStep"), i+1))
		d.Type(step)
		d.Settle()
	}
	click(t, d, a11y.RoleButton, i18n.T("sheet.advanced.ok"))
	e := s.activeDocument().editor
	name := filepath.Join(t.TempDir(), "process.docx")
	if err := e.Document.Save(t.Context(), name); err != nil {
		t.Fatal(err)
	}
	disk, err := docx.Open(t.Context(), name)
	if err != nil {
		t.Fatal(err)
	}
	items := disk.Body[0].(*docx.Paragraph).Inlines
	if len(items) != 1 {
		t.Fatalf("expected an inline process, got %v", items)
	}
	image, ok := items[0].(*docx.Image)
	if !ok || image.SmartArt == nil {
		t.Fatalf("missing SmartArt: %T", items[0])
	}
	labels := image.SmartArt.Text()
	if len(labels) != 3 || labels[1].Value != "Build" {
		t.Fatalf("invalid labels: %+v", labels)
	}
	_, shapes := image.SmartArt.Drawing()
	if len(shapes) != 5 {
		t.Fatalf("missing shapes: %+v", shapes)
	}
	other, err := disk.EditSmartArt(image, []string{"Plan", "Revise", "Review"})
	if err != nil || other.SmartArt.Text()[1].Value != "Revise" {
		t.Fatalf("editing new SmartArt failed: %v", err)
	}
}
