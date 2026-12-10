package engine_test

import (
	"image/color"
	"strings"
	"testing"

	"onepage-office/internal/core/pdf/engine"
)

func TestPDFParityPageContentRoundTrip(t *testing.T) {
	ctx := t.Context()
	doc := open(t, "simple")
	area := engine.Rect{Min: engine.Point{X: 80, Y: 200}, Max: engine.Point{X: 280, Y: 264}}
	b, err := engine.AddPageContent(ctx, doc, 0, engine.PageContent{Bounds: area, Text: "Inserted text", Rows: 2, Columns: 3})
	if err != nil {
		t.Fatal(err)
	}
	derived, err := engine.OpenDerived(ctx, doc, b)
	if err != nil {
		t.Fatal(err)
	}
	defer derived.Close()
	p, err := derived.Text(ctx, 0)
	if err != nil || !strings.Contains(strings.Join(strings.Fields(string(p.Runes)), " "), "Inserted text") {
		t.Fatalf("page text = %q, %v", string(p.Runes), err)
	}
	im, err := derived.Render(ctx, 0, 1, engine.RenderOpt{})
	if err != nil {
		t.Fatal(err)
	}
	if im.RGBAAt(180, 232) == (color.RGBA{255, 255, 255, 255}) {
		t.Fatal("the inner table rule is missing")
	}
}
