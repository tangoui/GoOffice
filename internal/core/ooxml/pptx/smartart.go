package pptx

import "fmt"

// EditSmartArt replaces a frame's diagram and leaves earlier snapshots intact.
func (s *Slide) EditSmartArt(frame *GraphicFrame, values []string) error {
	if frame == nil || frame.SmartArt == nil || s.pres == nil {
		return fmt.Errorf("SmartArt 已不存在")
	}
	var found bool
	walkShapes(s.Shapes, func(shape Shape) { found = found || shape == frame })
	if !found {
		return fmt.Errorf("SmartArt 已不存在")
	}
	diagram, err := frame.SmartArt.Edit(s.pres.pkg, s.part, s.pres.r, values)
	if err != nil {
		return err
	}
	if diagram != frame.SmartArt {
		frame.SmartArt = diagram
		s.Touch()
	}
	return nil
}
