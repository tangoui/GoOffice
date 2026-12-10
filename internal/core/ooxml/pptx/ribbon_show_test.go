package pptx

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestRibbonCustomShow(t *testing.T) {
	p := New()
	first := p.Slides[0]
	second := p.AddSlide(nil, 1)
	third := p.AddSlide(nil, 2)
	if err := p.SetCustomShow("Sales", []*Slide{third, first}); err != nil {
		t.Fatal(err)
	}
	if err := p.SetCustomShow("Support", []*Slide{second}); err != nil {
		t.Fatal(err)
	}
	p.SetSlideOrder([]*Slide{first, third})
	path := filepath.Join(t.TempDir(), "custom.pptx")
	if err := p.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	loaded, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	shows := loaded.CustomShows()
	if len(shows) != 1 || shows[0].Name != "Sales" || !slices.Equal(shows[0].Slides, []*Slide{loaded.Slides[1], loaded.Slides[0]}) {
		t.Fatalf("reopened shows = %+v", shows)
	}
	if !loaded.RemoveCustomShow("Sales") || len(loaded.CustomShows()) != 0 {
		t.Fatal("remove did not clear the named show")
	}
}
