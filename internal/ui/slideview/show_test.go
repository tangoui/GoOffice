package slideview

import (
	"testing"
	"time"

	"onepage-office/internal/core/ooxml/pptx"
)

func TestAnimationStepOrder(t *testing.T) {
	s := &pptx.Slide{Timing: &pptx.Timing{Effects: []pptx.Effect{
		{Shape: 2, Kind: "entr", Trigger: "onClick", DurMs: 500},
		{Shape: 3, Kind: "entr", Trigger: "withPrev", DurMs: 1000},
		{Shape: 4, Kind: "entr", Trigger: "afterPrev", DurMs: 200},
		{Shape: 5, Kind: "entr", Trigger: "onClick", DurMs: 100},
	}}}
	var now time.Time
	show := NewShow([]*pptx.Slide{s}, 0, func() time.Time { return now })
	if !show.Object(2).Hidden || !show.Object(5).Hidden {
		t.Fatal("entrances should wait")
	}
	show.Next()
	now = now.Add(400 * time.Millisecond)
	if show.Object(2).Progress != .8 || show.Object(3).Progress != .4 || !show.Object(4).Hidden {
		t.Fatal("wrong concurrent timing")
	}
	now = now.Add(700 * time.Millisecond)
	if show.Object(4).Progress != .5 || !show.Object(5).Hidden {
		t.Fatal("wrong after-previous timing")
	}
	show.Next()
	show.Prev()
	if show.Step != 1 || show.Object(4).Hidden || !show.Object(5).Hidden {
		t.Fatal("previous step was not restored")
	}
}
func TestShowNavigationKeys(t *testing.T) {
	s := NewShow([]*pptx.Slide{{}, {}, {}}, 0, time.Now)
	for _, key := range []string{"Right", "Left", "3", "Enter", "B", "W", "Escape"} {
		s.Key(key)
	}
	if s.Index != 2 || s.Blank != "white" || !s.Ended {
		t.Fatalf("state %+v", s)
	}
}
func TestHiddenSkipped(t *testing.T) {
	s := NewShow([]*pptx.Slide{{}, {Hidden: true}, {}}, 0, time.Now)
	s.Next()
	if s.Index != 2 {
		t.Fatal(s.Index)
	}
	s.Prev()
	if s.Index != 0 {
		t.Fatal(s.Index)
	}
}
func TestTransitionTiming(t *testing.T) {
	var now time.Time
	s := NewShow([]*pptx.Slide{{}, {Transition: &pptx.Transition{Kind: "push", DurMs: 800}}}, 0, func() time.Time { return now })
	s.Next()
	now = now.Add(400 * time.Millisecond)
	if kind, phase := s.Transition(); kind != "push" || phase != .5 {
		t.Fatalf("%q %v", kind, phase)
	}
}
func TestPresenterViewState(t *testing.T) {
	now := time.Unix(0, 0)
	s := NewShow([]*pptx.Slide{{Notes: "opening"}, {Hidden: true}, {}}, 0, func() time.Time { return now })
	now = now.Add(4 * time.Second)
	s.ToggleTimer()
	now = now.Add(time.Hour)
	p := s.Presenter()
	if p.Current != 0 || p.Next != 2 || p.Notes != "opening" || p.Elapsed != 4*time.Second || p.Total != 2 {
		t.Fatalf("%+v", p)
	}
}
