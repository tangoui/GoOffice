package pptx

import (
	"fmt"

	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/smartart"
)

func (s *Slide) AddSmartArt(pattern smartart.Template, name string, values []string, transform dml.Xfrm) (*GraphicFrame, error) {
	if s.pres == nil {
		return nil, fmt.Errorf("uninitialized slide")
	}
	d, err := smartart.Create(s.pres.pkg, s.part, s.pres.r, s.pres.a, pattern, values)
	if err != nil {
		return nil, err
	}
	frame := &GraphicFrame{SmartArt: d, Name: name, URI: d.Namespace(), Xfrm: transform}
	s.AddShape(frame)
	return frame, nil
}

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
	var diagram *smartart.Diagram
	var err error
	if pattern := frame.SmartArt.Template(); pattern != "" {
		diagram, err = smartart.Create(s.pres.pkg, s.part, s.pres.r, s.pres.a, pattern, values)
	} else {
		diagram, err = frame.SmartArt.Edit(s.pres.pkg, s.part, s.pres.r, values)
	}
	if err != nil {
		return err
	}
	if diagram != frame.SmartArt {
		frame.SmartArt = diagram
		s.Touch()
	}
	return nil
}
