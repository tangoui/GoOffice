package pptx

import (
	"context"
	"path/filepath"
	"testing"
)

func TestInkSaveRoundTrip(t *testing.T) {
	p := New()
	stroke := InkStroke{Tool: "highlighter", Color: "FFDD27", Width: .013, Points: []InkPoint{{.1, .2}, {.3, .5}, {.7, .8}}}
	if err := p.Slides[0].SetInk([]InkStroke{stroke}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "ink.pptx")
	ctx := context.Background()
	if err := p.Save(ctx, path); err != nil {
		t.Fatal(err)
	}
	open, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	slide := open.Slides[0]
	got := slide.Ink()
	if len(got) != 1 || got[0].Tool != stroke.Tool || got[0].Width != stroke.Width ||
		got[0].Color != stroke.Color || len(got[0].Points) != 3 || got[0].Points[2] != stroke.Points[2] {
		t.Fatalf("ink = %+v", got)
	}
	if path := open.related(slide.part, "ink", slide.inkRel); path == "" || open.pkg.Part(path).ContentType != "application/inkml+xml" {
		t.Fatal("ink part or relationship was missing")
	}
	p.DuplicateSlide(0)
	if err := p.Slides[1].SetInk(nil); err != nil {
		t.Fatal(err)
	}
	if err := p.Save(ctx, path); err != nil {
		t.Fatal(err)
	}
	open, err = Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if len(open.Slides[0].Ink()) != 1 || len(open.Slides[1].Ink()) != 0 {
		t.Fatal("erasing the duplicate changed the source")
	}
}
