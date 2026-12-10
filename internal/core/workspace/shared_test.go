package workspace

import (
	"testing"

	"onepage-office/internal/core/kind"
)

func TestSharedDocumentClose(t *testing.T) {
	first, second := New(), New()
	doc := first.New(kind.PPT)
	doc.Dirty = true
	if !second.Share(doc) || second.Active() != doc || doc.ViewCount() != 2 {
		t.Fatal("the other window did not share the document")
	}
	if duplicate := second.New(kind.PPT); duplicate.ID == doc.ID {
		t.Fatal("new local document reused the shared ID")
	}
	if first.Close(doc.ID) || doc.ViewCount() != 1 {
		t.Fatal("closing one window prompted or failed to detach the view")
	}
	if !second.Close(doc.ID) {
		t.Fatal("dirty last view closed without confirmation")
	}
	second.ForceClose(doc.ID)
	if doc.ViewCount() != 0 {
		t.Fatal("the last view was not detached")
	}
}
