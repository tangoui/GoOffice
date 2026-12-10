package docview

import (
	"path/filepath"
	"testing"

	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/ui/layout"
)

func TestWordRestrictionPersistsAndStopsEditing(t *testing.T) {
	d := docx.New()
	e := New(d, fixedWidth{}, layout.Options{})
	e.Paste("original")
	e.SetReadOnly(true)
	path := filepath.Join(t.TempDir(), "protected.docx")
	if err := d.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	reopened, err := docx.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	view := New(reopened, fixedWidth{}, layout.Options{})
	view.Paste("blocked")
	if text := reopened.Body[0].(*docx.Paragraph).Text(); text != "original" {
		t.Fatalf("restricted text = %q", text)
	}
	if !view.SetReadOnly(false) {
		t.Fatal("could not stop protection")
	}
	view.Paste("allowed ")
	if text := reopened.Body[0].(*docx.Paragraph).Text(); text != "allowed original" {
		t.Fatalf("unrestricted text = %q", text)
	}
}
