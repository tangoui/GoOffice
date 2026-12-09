package pptx

import (
	"crypto/sha256"
	"encoding/json"
)

type SlideChangeKind uint8

const (
	ChangedSlide SlideChangeKind = iota + 1
	AddedSlide
	RemovedSlide
)

type SlideChange struct {
	Kind          SlideChangeKind
	Before, After int // Zero-based slide numbers. -1 denotes a missing slide.
}

// Compare identifies changed slides in presentation order.
func Compare(before, after *Presentation) []SlideChange {
	var changes []SlideChange
	for i := 0; i < max(len(before.Slides), len(after.Slides)); i++ {
		switch {
		case i >= len(before.Slides):
			changes = append(changes, SlideChange{Kind: AddedSlide, Before: -1, After: i})
		case i >= len(after.Slides):
			changes = append(changes, SlideChange{Kind: RemovedSlide, Before: i, After: -1})
		case slideFingerprint(before.Slides[i]) != slideFingerprint(after.Slides[i]):
			changes = append(changes, SlideChange{Kind: ChangedSlide, Before: i, After: i})
		}
	}
	return changes
}

func slideFingerprint(slide *Slide) [32]byte {
	h := sha256.New()
	p := slide.pres
	root := p.writeSlide(slide)
	_ = root.Encode(h)
	h.Write([]byte(slide.Notes))
	encoder := json.NewEncoder(h)
	_ = encoder.Encode(p.Theme)
	_ = encoder.Encode(slide.Layout)
	comments, _ := slide.Comments()
	_ = encoder.Encode(comments)
	walkShapes(slide.Shapes, func(s Shape) {
		switch shape := s.(type) {
		case *Pic:
			data, _ := p.ImageData(slide, shape.RelID)
			h.Write(data)
		case *GraphicFrame:
			data, _ := p.ChartData(slide, shape.RelID)
			h.Write(data)
		}
	})
	var value [32]byte
	copy(value[:], h.Sum(nil))
	return value
}
