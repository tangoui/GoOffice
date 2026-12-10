package shell

import (
	"path/filepath"
	"testing"

	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/docx"
)

func TestVersionHistoryFromWordSave(t *testing.T) {
	s := newTestShell(t, kind.Home)
	path := filepath.Join(t.TempDir(), "history.docx")
	if err := docx.New().Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	s.OpenPaths([]string{path})
	tab := s.ws.Active()
	word := s.activeDocument()
	if word == nil || !s.saveWord(tab, word, false, false, false) {
		t.Fatal("could not save Word document")
	}
	s.fileMenuItems()[12].Run()
	if len(s.history.versions) != 1 {
		t.Fatalf("history = %v", s.history.versions)
	}
	s.openHistoryPreview(tab, s.history.versions[0])
	if _, ok := s.ws.Active().Payload.(*versionPreview); !ok || s.canSaveDocument() {
		t.Fatal("version should open in its own read-only tab")
	}
	s.close(s.ws.Active().ID)
}
