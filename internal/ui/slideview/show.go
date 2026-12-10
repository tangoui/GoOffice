package slideview

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"onepage-office/internal/core/ooxml/pptx"
)

type Show struct {
	Slides                                      []*pptx.Slide
	Index, Step                                 int
	Loop, Ended                                 bool
	Blank                                       string
	now                                         func() time.Time
	visible                                     []int
	motions                                     []motion
	lastStep                                    int
	started, stepStart, timeStarted, timePaused time.Time
	paused, restore                             bool
	number                                      string
	visit                                       int
	rehearsal                                   map[int]time.Duration
	rehearsalStart                              time.Time
}

func NewShow(slides []*pptx.Slide, first int, now func() time.Time) *Show {
	if now == nil {
		now = time.Now
	}
	s := &Show{Slides: slides, now: now, timeStarted: now()}
	for i, slide := range slides {
		if !slide.Hidden {
			s.visible = append(s.visible, i)
		}
	}
	if len(s.visible) == 0 {
		s.Ended = true
		return s
	}
	at, _ := slices.BinarySearch(s.visible, first)
	if at == len(s.visible) {
		at = 0
	}
	s.jump(s.visible[at], true)
	return s
}
func (s *Show) Jump(index int) bool {
	if !slices.Contains(s.visible, index) {
		return false
	}
	s.jump(index, true)
	return true
}
func (s *Show) jump(index int, transition bool) {
	now := s.now()
	s.recordTime(now)
	s.Index, s.Step, s.Blank = index, 0, ""
	s.started, s.stepStart = now, now
	s.visit++
	s.motions, s.lastStep = timeline(s.Slides[index], false)
	s.restore = !transition
}
func (s *Show) Next() {
	if s.Ended {
		return
	}
	if s.Blank != "" {
		s.Blank = ""
		return
	}
	if s.Step < s.lastStep {
		s.Step++
		s.stepStart = s.now()
		s.restore = false
		return
	}
	at := slices.Index(s.visible, s.Index)
	if at+1 < len(s.visible) {
		s.jump(s.visible[at+1], true)
	} else if s.Loop {
		s.jump(s.visible[0], true)
	} else {
		s.End()
	}
}
func (s *Show) Prev() {
	if s.Ended {
		return
	}
	if s.Blank != "" {
		s.Blank = ""
		return
	}
	if s.Step > 0 {
		s.Step--
		s.restore = true
		return
	}
	if at := slices.Index(s.visible, s.Index); at > 0 {
		s.jump(s.visible[at-1], false)
		s.Step = s.lastStep
	}
}
func (s *Show) Key(key string) {
	if len(key) == 1 && key[0] >= '0' && key[0] <= '9' {
		if len(s.number) < 7 {
			s.number += key
		}
		return
	}
	if key == "Enter" && s.number != "" {
		n, _ := strconv.Atoi(s.number)
		s.number = ""
		s.Jump(n - 1)
		return
	}
	s.number = ""
	switch strings.ToLower(key) {
	case "right", "down", "space", "enter", "pagedown", "n", "click":
		s.Next()
	case "left", "up", "backspace", "pageup", "p":
		s.Prev()
	case "escape":
		s.End()
	case "home":
		if len(s.visible) > 0 {
			s.Jump(s.visible[0])
		}
	case "end":
		if len(s.visible) > 0 {
			s.Jump(s.visible[len(s.visible)-1])
		}
	case "b":
		if s.Blank == "black" {
			s.Blank = ""
		} else {
			s.Blank = "black"
		}
	case "w":
		if s.Blank == "white" {
			s.Blank = ""
		} else {
			s.Blank = "white"
		}
	}
}
func (s *Show) Object(id int) AnimationFrame {
	elapsed := s.now().Sub(s.stepStart)
	if s.restore {
		elapsed = time.Duration(1<<63 - 1)
	}
	return evaluate(s.motions, s.Step, id, elapsed)
}
func (s *Show) Transition() (string, float64) {
	if s.Ended || s.restore {
		return "", 1
	}
	tr := s.Slides[s.Index].Transition
	if tr == nil || tr.Kind == "" {
		return "", 1
	}
	return tr.Kind, Phase(s.now().Sub(s.started), tr.DurMs)
}
func (s *Show) Moving() bool {
	if s.Ended {
		return false
	}
	_, phase := s.Transition()
	if phase < 1 {
		return true
	}
	if s.restore {
		return false
	}
	for _, m := range s.motions {
		if s.Step == m.step && s.now().Sub(s.stepStart) < m.end {
			return true
		}
	}
	return false
}

type PresenterState struct {
	Current, Next, Page, Total int
	Notes                      string
	Elapsed                    time.Duration
	Paused                     bool
}

func (s *Show) Presenter() PresenterState {
	at := slices.Index(s.visible, s.Index)
	p := PresenterState{Current: s.Index, Next: -1, Page: at + 1, Total: len(s.visible), Paused: s.paused}
	if at >= 0 {
		p.Notes = s.Slides[s.Index].Notes
		if at+1 < len(s.visible) {
			p.Next = s.visible[at+1]
		}
	}
	now := s.now()
	if s.paused {
		now = s.timePaused
	}
	p.Elapsed = now.Sub(s.timeStarted)
	return p
}
func (s *Show) ToggleTimer() {
	now := s.now()
	s.recordTime(now)
	if s.paused {
		s.timeStarted = s.timeStarted.Add(now.Sub(s.timePaused))
	} else {
		s.timePaused = now
	}
	s.paused = !s.paused
}
func (s *Show) ResetTimer() {
	s.timeStarted = s.now()
	if s.paused {
		s.timePaused = s.timeStarted
	}
}

func (s *Show) Visit() int { return s.visit }

func (s *Show) End() {
	if !s.Ended {
		s.recordTime(s.now())
		s.Ended = true
	}
}

func (s *Show) StartRehearsal() {
	s.rehearsal = make(map[int]time.Duration)
	s.rehearsalStart = s.now()
}

func (s *Show) recordTime(now time.Time) {
	if s.rehearsal == nil {
		return
	}
	if !s.paused && !s.Ended && now.After(s.rehearsalStart) {
		s.rehearsal[s.Index] += now.Sub(s.rehearsalStart)
	}
	s.rehearsalStart = now
}

func (s *Show) FinishRehearsal() map[int]time.Duration {
	s.recordTime(s.now())
	result := s.rehearsal
	s.rehearsal = nil
	return result
}

func (s *Show) AdvanceDeadline(kiosk time.Duration) (time.Time, bool) {
	if s.Ended || s.Blank != "" || s.rehearsal != nil {
		return time.Time{}, false
	}
	if kiosk > 0 {
		if d, ok := s.Slides[s.Index].AdvanceTime(); ok {
			kiosk = max(time.Millisecond, d)
		}
		return s.stepStart.Add(kiosk), true
	}
	if s.Step >= s.lastStep {
		if d, ok := s.Slides[s.Index].AdvanceTime(); ok {
			return s.started.Add(d), true
		}
	}
	return time.Time{}, false
}

// SetExportTime distributes click steps over the recorded slide duration.
func (s *Show) SetExportTime(at, duration time.Duration) {
	s.started = s.now().Add(-at)
	s.Step = 0
	var stepAt time.Duration
	for step := 1; step <= s.lastStep; step++ {
		next := duration * time.Duration(step) / time.Duration(s.lastStep+1)
		if next > at {
			break
		}
		s.Step, stepAt = step, next
	}
	s.stepStart = s.started.Add(stepAt)
}
