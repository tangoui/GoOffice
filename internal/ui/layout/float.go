package layout

import (
	"gooffice/internal/core/ooxml/docx"
)

const emuPerPoint = 12700

type ImageBox struct {
	Frame Rect
	Image *docx.Image
	Path  []int
	Wrap  string
}

func (b ImageBox) Bounds() Rect { return b.Frame }

func imageBox(image *docx.Image, path []int, width float64) ImageBox {
	w := max(0, float64(image.WidthEMU)/emuPerPoint)
	h := max(0, float64(image.HeightEMU)/emuPerPoint)
	if w > width && width > 0 {
		h *= width / w
		w = width
	}
	return ImageBox{
		Image: image, Path: path, Wrap: image.Wrap,
		Frame: Rect{W: w, H: h},
	}
}

func floatingArea(width float64, images []ImageBox) lineArea {
	return func(y, height float64) (left, right, top float64) {
		const gap = 4
		for {
			left, right, top = 0, width, y
			for _, image := range images {
				r := image.Frame
				if y >= r.Y+r.H+gap || y+height <= r.Y-gap {
					continue
				}
				switch image.Wrap {
				case "topBottom":
					top = max(top, r.Y+r.H+gap)
				case "square", "tight":
					// Tight wrapping uses the rectangular outline for images
					// without an explicit wrapping polygon.
					if r.X-left >= right-r.X-r.W {
						right = min(right, r.X-gap)
					} else {
						left = max(left, r.X+r.W+gap)
					}
					if right-left < 1 {
						top = max(top, r.Y+r.H+gap)
					}
				}
			}
			if top == y {
				return
			}
			y = top
		}
	}
}
