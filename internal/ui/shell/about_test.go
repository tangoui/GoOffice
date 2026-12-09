package shell

import (
	"testing"

	"gooffice/internal/core/kind"
	"gooffice/internal/core/workspace"
)

func TestUpdateRestartRequiresSavedDocuments(t *testing.T) {
	s := &Shell{ws: workspace.New()}
	if !s.canRestartForUpdate() {
		t.Fatal("fresh workspace should restart")
	}
	doc := s.ws.New(kind.DOC)
	doc.Dirty = true
	if s.canRestartForUpdate() {
		t.Fatal("restart would discard edits")
	}
	doc.Dirty = false
	if !s.canRestartForUpdate() {
		t.Fatal("saved workspace should restart")
	}
}
