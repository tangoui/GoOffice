package engine_test

import (
	"strings"
	"testing"

	"onepage-office/internal/core/pdf/engine"
)

func TestPDFCatalogRoundTrip(t *testing.T) {
	ctx := t.Context()
	doc := open(t, "outline")
	initial := doc.Outline()
	if len(initial) == 0 {
		t.Fatal("fixture has no bookmarks")
	}
	generate := func(src engine.Doc, operation, title string) engine.Doc {
		t.Helper()
		result, err := engine.WritePDFCatalog(ctx, src, operation, title, "Page %d")
		if err != nil {
			t.Fatal(err)
		}
		out, err := engine.OpenDerived(ctx, src, result)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { out.Close() })
		return out
	}
	created := generate(doc, "generate", "Contents")
	if got := created.PageCount(); got != doc.PageCount()+1 {
		t.Fatalf("page count after adding a catalog = %d", got)
	}
	page, err := created.Text(ctx, 0)
	if err != nil || !strings.Contains(string(page.Runes), "Contents") {
		t.Fatalf("catalog title = %q (%v)", string(page.Runes), err)
	}
	links, err := created.Annotations(ctx, 0)
	if err != nil || len(links) == 0 || links[0].Destination != initial[0].Page+2 {
		t.Fatalf("catalog destinations = %#v (%v)", links, err)
	}
	updated := generate(created, "update", "New contents")
	page, err = updated.Text(ctx, 0)
	if err != nil || !strings.Contains(strings.Join(strings.Fields(string(page.Runes)), " "), "New contents") || updated.PageCount() != created.PageCount() {
		t.Fatalf("updated catalog = %q, %d pages (%v)", string(page.Runes), updated.PageCount(), err)
	}
	deleted := generate(updated, "delete", "")
	if deleted.PageCount() != doc.PageCount() || len(deleted.Outline()) == 0 || deleted.Outline()[0].Page != initial[0].Page {
		t.Fatalf("catalog removal lost or moved an original bookmark: %#v", deleted.Outline())
	}
}
