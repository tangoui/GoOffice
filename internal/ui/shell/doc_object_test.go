package shell

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/docx"
)

func TestWordOfficeObjectRibbon(t *testing.T) {
	work := t.TempDir()
	input := filepath.Join(work, "嵌入.docx")
	object := docx.New()
	object.InsertParagraph(0, &docx.Paragraph{Inlines: []docx.Inline{&docx.Run{Text: "Embedded content"}}})
	if err := object.Save(t.Context(), input); err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(input)
	if err != nil {
		t.Fatal(err)
	}
	s := newTestShell(t, kind.DOC)
	s.docSave.objectPick = func() (string, error) { return input, nil }
	d := driverFor(s)
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.insert"))
	click(t, d, a11y.RoleButton, i18n.T("doc.parity.object"))
	name := filepath.Join(work, "container.docx")
	if err := s.activeDocument().editor.Document.Save(t.Context(), name); err != nil {
		t.Fatal(err)
	}
	saved, err := docx.Open(t.Context(), name)
	if err != nil {
		t.Fatal(err)
	}
	objects := saved.Attachments()
	if len(objects) != 1 || objects[0].Name != "嵌入.docx" || objects[0].ProgID != "Word.Document.12" {
		t.Fatalf("saved objects: %+v", objects)
	}
	got, err := saved.AttachmentData(objects[0])
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("embedded package differs: %v", err)
	}
}
