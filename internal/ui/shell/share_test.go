package shell

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/tangoui/tango/sys/share"

	"onepage-office/internal/core/kind"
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

func TestShareFallsBackToRevealingTheFile(t *testing.T) {
	revealed := 0
	reveal := func() error { revealed++; return nil }
	if err := shareOrReveal(errors.New("tango/darwin: no visible window to show the share picker from"), reveal); !errors.Is(err, errShareRevealed) || revealed != 1 {
		t.Fatalf("err = %v, revealed %d times", err, revealed)
	}
	if err := shareOrReveal(share.ErrCanceled, reveal); !errors.Is(err, share.ErrCanceled) || revealed != 1 {
		t.Fatalf("cancel revealed the file: err = %v", err)
	}
	if err := shareOrReveal(nil, reveal); err != nil || revealed != 1 {
		t.Fatalf("a successful share revealed the file: err = %v", err)
	}
}
