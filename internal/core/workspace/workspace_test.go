package workspace

import (
	"errors"
	"testing"

	"onepage-office/internal/core/kind"
)

func TestOpenSamePathActivates(t *testing.T) {
	w := New()
	first, err := w.Open("a.pdf")
	if err != nil {
		t.Fatal(err)
	}
	w.Activate("home")
	again, err := w.Open("./a.pdf")
	if err != nil {
		t.Fatal(err)
	}
	if again != first || w.Active() != first || len(w.Docs()) != 2 {
		t.Fatalf("reopening file created another tab or did not activate the first tab")
	}
}

func TestOpenUnsupported(t *testing.T) {
	w := New()
	before := len(w.Docs())
	if _, err := w.Open("a.bin"); !errors.Is(err, ErrUnsupported) || len(w.Docs()) != before {
		t.Fatalf("open unsupported returned %v with %d tabs", err, len(w.Docs()))
	}
}

func TestHomeNotClosable(t *testing.T) {
	w := New()
	w.Close("home")
	w.ForceClose("home")
	if len(w.Docs()) != 1 || w.Active().ID != "home" {
		t.Fatal("home was closed")
	}
}

func TestCloseActivatesNeighbor(t *testing.T) {
	w := New()
	left, middle, right := w.New(kind.DOC), w.New(kind.XLS), w.New(kind.PPT)
	w.Activate(middle.ID)
	w.Close(middle.ID)
	if w.Active() != right {
		t.Fatal("did not activate right neighbor")
	}
	w.Close(right.ID)
	if w.Active() != left {
		t.Fatal("did not activate left neighbor")
	}
}

func TestZoomClamp(t *testing.T) {
	w := New()
	doc := w.New(kind.DOC)
	w.SetZoom(doc.ID, 30)
	if doc.Zoom != 50 {
		t.Errorf("zoom = %d, want 50", doc.Zoom)
	}
	w.SetZoom(doc.ID, 260)
	if doc.Zoom != 200 {
		t.Errorf("zoom = %d, want 200", doc.Zoom)
	}
}

func TestUntitledNumbering(t *testing.T) {
	w := New()
	for _, tt := range []struct {
		k    kind.Kind
		want string
	}{
		{kind.DOC, "未命名文字文档 1"}, {kind.DOC, "未命名文字文档 2"}, {kind.XLS, "未命名表格 1"},
	} {
		if doc := w.New(tt.k); doc.Title != tt.want {
			t.Errorf("new %s title = %q, want %q", tt.k.Label(), doc.Title, tt.want)
		}
	}
}

func TestDirtyTabRequiresConfirmation(t *testing.T) {
	w := New()
	doc := w.New(kind.DOC)
	doc.Dirty = true
	if !w.Close(doc.ID) || w.Active() != doc {
		t.Fatal("dirty tab was closed without confirmation")
	}
	w.ForceClose(doc.ID)
	if len(w.Docs()) != 1 {
		t.Fatal("force close left the dirty tab open")
	}
}
