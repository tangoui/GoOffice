package shell

import (
	"path/filepath"
	"testing"
	"time"

	"gooffice/internal/core/kind"
)

func TestShareSendsTheSavedFile(t *testing.T) {
	s := newTestShell(t, kind.XLS)
	if s.canShare() {
		t.Fatal("share enabled without a share backend")
	}
	got := make(chan string, 1)
	s.shareFile = func(path string) error { got <- path; return nil }
	doc := s.ws.Active()
	doc.Path = filepath.Join(t.TempDir(), "plan.xlsx")
	doc.Dirty = false
	if !s.canShare() {
		t.Fatal("share disabled for a saved workbook")
	}
	s.shareActive()
	select {
	case path := <-got:
		if path != doc.Path {
			t.Fatalf("shared %q, want %q", path, doc.Path)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("share sheet not opened")
	}

	s.ws.Activate("home")
	if s.canShare() {
		t.Fatal("share enabled on the home tab")
	}
}
