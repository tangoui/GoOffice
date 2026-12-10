package pptx

import (
	"path/filepath"
	"testing"
)

func TestRibbonSmartAnimation(t *testing.T) {
	p := New()
	slide := p.Slides[0]
	text, pic := &SpShape{}, &Pic{}
	slide.AddShape(text)
	slide.AddShape(pic)
	slide.Timing = &Timing{Effects: []Effect{{Shape: text.ID, Kind: "emph", Preset: "6", Trigger: "onClick", DurMs: 500}}}
	if count := slide.AnimateObjects([]int{pic.ID, text.ID}); count != 2 {
		t.Fatalf("animated %d objects", count)
	}
	if count := slide.AnimateObjects([]int{pic.ID, text.ID}); count != 0 {
		t.Fatalf("repeat added %d effects", count)
	}
	name := filepath.Join(t.TempDir(), "smart.pptx")
	if err := p.Save(t.Context(), name); err != nil {
		t.Fatal(err)
	}
	loaded, err := Open(t.Context(), name)
	if err != nil {
		t.Fatal(err)
	}
	effects := loaded.Slides[0].Timing.Effects
	if len(effects) != 3 || effects[0].Kind != "emph" || effects[1].Shape != text.ID || effects[2].Shape != pic.ID ||
		effects[1].Preset != "10" || effects[2].Preset != "23" || effects[2].Trigger != "afterPrev" {
		t.Fatalf("smart effects = %+v", effects)
	}
}
