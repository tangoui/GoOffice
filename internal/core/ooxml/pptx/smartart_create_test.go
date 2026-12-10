package pptx

import (
	"path/filepath"
	"testing"

	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/smartart"
)

func TestCreateSmartArtRoundTrip(t *testing.T) {
	deck := New()
	slide := deck.Slides[0]
	for _, pattern := range smartart.Templates() {
		frame, err := slide.AddSmartArt(pattern, "Diagram", []string{"Parent", "Child", "Next"},
			dml.Xfrm{ExtCX: 8000000, ExtCY: 4800000})
		if err != nil {
			t.Fatal(err)
		}
		if err := slide.EditSmartArt(frame, []string{"Root", "Child", "Next", "New"}); err != nil {
			t.Fatal(err)
		}
		if err := slide.EditSmartArt(frame, []string{"Root", "Child", "New"}); err != nil {
			t.Fatal(err)
		}
	}
	file := filepath.Join(t.TempDir(), "smartart.pptx")
	if err := deck.Save(t.Context(), file); err != nil {
		t.Fatal(err)
	}
	got, err := Open(t.Context(), file)
	if err != nil {
		t.Fatal(err)
	}
	for i, pattern := range smartart.Templates() {
		frame := got.Slides[0].Shapes[i].(*GraphicFrame)
		if frame.SmartArt.Template() != pattern || len(frame.SmartArt.Text()) != 3 || frame.SmartArt.Text()[2].Value != "New" {
			t.Fatalf("lost %s diagram and edited nodes after reopening", pattern)
		}
		_, shapes := frame.SmartArt.Drawing()
		if len(shapes) < 3 {
			t.Fatalf("%s has %d cached shapes", pattern, len(shapes))
		}
		graphic := frame.source.Child(got.a, "graphic").Child(got.a, "graphicData")
		refs := smartart.References(graphic)
		for key, kind := range map[string]string{"dm": "diagramData", "lo": "diagramLayout", "qs": "diagramQuickStyle", "cs": "diagramColors"} {
			if id := refs.Get(got.r, key); id == "" || got.related(got.Slides[0].part, kind, id) == "" {
				t.Fatalf("missing %s relationship for %s", kind, pattern)
			}
		}
	}
}
