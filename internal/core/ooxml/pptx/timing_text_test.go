package pptx

import (
	"path/filepath"
	"testing"

	"onepage-office/internal/core/ooxml/dml"
)

func TestTextAnimationRoundTrip(t *testing.T) {
	deck := New()
	slide := deck.Slides[0]
	for _, build := range []TextBuild{TextByParagraph, TextByWord, TextByLetter} {
		shape := &SpShape{Text: &dml.TextBody{Paras: []dml.Para{{Runs: []dml.Run{{Text: "One two"}}}, {Runs: []dml.Run{{Text: "Three four"}}}}}}
		slide.AddShape(shape)
		if slide.Timing == nil {
			slide.Timing = &Timing{}
		}
		slide.Timing.Effects = append(slide.Timing.Effects, Effect{Shape: shape.ID, Kind: "entr", Preset: "1", Trigger: "onClick", DurMs: 500, TextBuild: build})
	}
	file := filepath.Join(t.TempDir(), "build.pptx")
	if err := deck.Save(t.Context(), file); err != nil {
		t.Fatal(err)
	}
	got, err := Open(t.Context(), file)
	if err != nil {
		t.Fatal(err)
	}
	slide = got.Slides[0]
	timing := slide.root.Child(got.p, "timing")
	if build := timing.Child(got.p, "bldLst").Child(got.p, "bldP"); build.Get("", "build") != "p" {
		t.Fatalf("paragraph build markup = %+v", build)
	}
	for i, want := range []TextBuild{TextByParagraph, TextByWord, TextByLetter} {
		if actual := slide.Timing.Effects[i].TextBuild; actual != want {
			t.Errorf("effect %d build = %q, wanted %q", i, actual, want)
		}
	}
	slide.Timing.Effects[0].TextBuild = TextByLetter
	slide.Touch()
	if err := got.Save(t.Context(), file); err != nil {
		t.Fatal(err)
	}
	got, err = Open(t.Context(), file)
	if err != nil {
		t.Fatal(err)
	}
	if actual := got.Slides[0].Timing.Effects[0].TextBuild; actual != TextByLetter {
		t.Fatalf("changed build = %q", actual)
	}
}
