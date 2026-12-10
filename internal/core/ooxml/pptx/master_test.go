package pptx

import (
	"context"
	"path/filepath"
	"testing"

	"onepage-office/internal/core/ooxml/dml"
)

func TestLayoutCRUDRoundTrip(t *testing.T) {
	ctx := context.Background()
	p := New()
	m := p.Masters[0]
	source := p.Layouts[0]
	duplicate, err := p.CreateLayout(m, source, "Copy")
	if err != nil {
		t.Fatal(err)
	}
	blank, err := p.CreateLayout(m, nil, "Temporary")
	if err != nil {
		t.Fatal(err)
	}
	if err := p.DeleteLayout(blank); err != nil {
		t.Fatal(err)
	}
	shapes := append([]Shape(nil), duplicate.Shapes...)
	title := *shapes[0].(*SpShape)
	title.Xfrm.OffX++
	shapes[0] = &title
	if err := p.EditLayout(duplicate, "Custom", dml.Paint{}, shapes); err != nil {
		t.Fatal(err)
	}
	if source.Shapes[0].(*SpShape).Xfrm.OffX == title.Xfrm.OffX {
		t.Fatal("editing the duplicate changed the original")
	}
	p.AddSlide(duplicate, 1)
	if err := p.DeleteLayout(duplicate); err == nil {
		t.Fatal("deleted an in-use layout")
	}
	if err := p.SetMasterTheme(m, "Georgia", "Arial", map[string]string{"accent1": "112233"}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "master.pptx")
	if err := p.Save(ctx, path); err != nil {
		t.Fatal(err)
	}
	got, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	l := got.Slides[1].Layout
	if l.Name != "Custom" || l.Shapes[0].(*SpShape).Xfrm != title.Xfrm || len(got.Layouts) != 7 {
		t.Fatalf("layout did not round trip: %+v", l)
	}
	if l.Master.Theme.MajorFont != "Georgia" || l.Master.Theme.MinorFont != "Arial" || l.Master.Theme.Colors["accent1"].Value != "112233" {
		t.Fatalf("theme did not round trip: %+v", l.Master.Theme)
	}
}
