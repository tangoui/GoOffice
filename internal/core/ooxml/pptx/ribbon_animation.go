package pptx

import "slices"

// AnimateObjects appends entrance effects in slide order and keeps existing
// effects. A sequence starts on click and plays the following objects in order.
func (s *Slide) AnimateObjects(ids []int) int {
	existing := map[int]bool{}
	if s.Timing != nil {
		for _, effect := range s.Timing.Effects {
			if effect.Kind == "entr" {
				existing[effect.Shape] = true
			}
		}
	}
	var next []Effect
	walkShapes(s.Shapes, func(shape Shape) {
		id := shapeID(shape)
		if id <= 0 || !slices.Contains(ids, id) || existing[id] {
			return
		}
		preset := "10" // Fade.
		switch shape.(type) {
		case *Pic, *GraphicFrame:
			preset = "23" // Zoom.
		case *RawShape:
			return
		}
		trigger := "afterPrev"
		if len(next) == 0 {
			trigger = "onClick"
		}
		next = append(next, Effect{Shape: id, Kind: "entr", Preset: preset, Trigger: trigger, DurMs: 500})
	})
	if len(next) > 0 {
		if s.Timing == nil {
			s.Timing = &Timing{}
		}
		s.Timing.Effects = append(s.Timing.Effects, next...)
		s.Touch()
	}
	return len(next)
}
