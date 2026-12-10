package slideview

import (
	"testing"
	"time"

	"onepage-office/internal/core/ooxml/pptx"
)

func TestRehearsalTracksSlidesAndExcludesPauses(t *testing.T) {
	now := time.Unix(100, 0)
	page := &pptx.Slide{Timing: &pptx.Timing{Effects: []pptx.Effect{{Shape: 3, Trigger: "onClick", DurMs: 100}}}}
	show := NewShow([]*pptx.Slide{page, {Hidden: true}, {}}, 0, func() time.Time { return now })
	show.StartRehearsal()
	now = now.Add(time.Second)
	show.Next()
	show.ToggleTimer()
	now = now.Add(4 * time.Second)
	show.ToggleTimer()
	now = now.Add(time.Second)
	show.Next()
	now = now.Add(3 * time.Second)
	show.Key("Escape")
	now = now.Add(5 * time.Second)
	times := show.FinishRehearsal()
	if len(times) != 2 || times[0] != 2*time.Second || times[2] != 3*time.Second {
		t.Fatalf("durations = %v", times)
	}
	if _, ok := show.AdvanceDeadline(5 * time.Second); ok {
		t.Fatal("ended show has a deadline")
	}
}

func TestStoredTimingOnlyAdvancesAfterClickAnimations(t *testing.T) {
	now := time.Unix(100, 0)
	page := &pptx.Slide{Timing: &pptx.Timing{Effects: []pptx.Effect{{Shape: 3, Trigger: "onClick", DurMs: 100}}}}
	page.SetAdvanceTime(time.Second)
	show := NewShow([]*pptx.Slide{page, {}}, 0, func() time.Time { return now })
	if _, ok := show.AdvanceDeadline(0); ok {
		t.Fatal("timing bypasses click animation")
	}
	now = now.Add(500 * time.Millisecond)
	show.Next()
	if at, ok := show.AdvanceDeadline(0); !ok || !at.Equal(time.Unix(101, 0)) {
		t.Fatalf("deadline = %v, %t", at, ok)
	}
}
